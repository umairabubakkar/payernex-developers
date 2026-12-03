<?php
/**
 * PayerNex API client for PHP 7.2+ (needs the curl extension).
 * Docs: https://payernex.com/developers/api
 *
 *   require 'PayerNex.php';
 *   $pnx = new PayerNex\Client(getenv('PAYERNEX_API_KEY'));
 *   $order = $pnx->createOrder(['amount' => 25, 'currency' => 'USD', 'ipn_url' => 'https://shop.example/ipn.php']);
 *   header('Location: ' . $order['checkout_url']);
 *
 *   // ipn.php
 *   $raw = file_get_contents('php://input');
 *   $event = PayerNex\Client::parseWebhook($raw, $_SERVER['HTTP_X_SIGNATURE'] ?? '', getenv('PAYERNEX_WEBHOOK_SECRET'));
 *   $fresh = $pnx->getOrder($event['order_ref']); // trust this, not the webhook body
 *   if ($fresh['status'] === 'paid') { ... }
 */

namespace PayerNex;

class PayerNexException extends \Exception
{
    /** @var mixed */
    public $body;

    public function __construct($message, $status = 0, $body = null)
    {
        parent::__construct($message, (int) $status);
        $this->body = $body;
    }
}

class Client
{
    private $apiKey;
    private $baseUrl;
    private $timeout;

    public function __construct($apiKey, $baseUrl = 'https://payernex.com', $timeout = 30)
    {
        if (!$apiKey) {
            throw new \InvalidArgumentException('PayerNex: an API key is required');
        }
        $this->apiKey = (string) $apiKey;
        $this->baseUrl = rtrim($baseUrl, '/');
        $this->timeout = (int) $timeout;
    }

    /** True when the key is a sandbox key (orders can only be paid by simulation). */
    public function isTestMode()
    {
        return strpos($this->apiKey, 'test_') === 0;
    }

    /**
     * @return array the "data" object of the response
     * @throws PayerNexException
     */
    public function request($method, $path, $body = null)
    {
        $ch = curl_init($this->baseUrl . $path);
        $headers = ['Authorization: Bearer ' . $this->apiKey, 'Accept: application/json'];
        $opts = [
            CURLOPT_CUSTOMREQUEST => $method,
            CURLOPT_RETURNTRANSFER => true,
            CURLOPT_TIMEOUT => $this->timeout,
            CURLOPT_CONNECTTIMEOUT => 10,
        ];
        if ($body !== null) {
            $headers[] = 'Content-Type: application/json';
            $opts[CURLOPT_POSTFIELDS] = json_encode($body);
        }
        $opts[CURLOPT_HTTPHEADER] = $headers;
        curl_setopt_array($ch, $opts);
        $raw = curl_exec($ch);
        $status = (int) curl_getinfo($ch, CURLINFO_HTTP_CODE);
        $err = curl_error($ch);
        if (PHP_VERSION_ID < 80000) {
            curl_close($ch); // no-op (and deprecated) since PHP 8
        }
        if ($raw === false) {
            throw new PayerNexException('PayerNex request failed: ' . $err);
        }
        $json = json_decode($raw, true);
        if ($status < 200 || $status >= 300 || !is_array($json) || (isset($json['success']) && $json['success'] === false) || (isset($json['status']) && $json['status'] === 'error')) {
            $msg = is_array($json) && isset($json['error']) ? $json['error'] : (is_array($json) && isset($json['message']) && is_string($json['message']) ? $json['message'] : 'PayerNex HTTP ' . $status);
            throw new PayerNexException($msg, $status, is_array($json) ? $json : $raw);
        }
        return isset($json['data']) ? $json['data'] : $json;
    }

    /** POST /api/v1/create-order */
    public function createOrder(array $params)
    {
        return $this->request('POST', '/api/v1/create-order', $params);
    }

    /** GET /api/v1/order/{ref} */
    public function getOrder($orderRef)
    {
        return $this->request('GET', '/api/v1/order/' . rawurlencode($orderRef));
    }

    /** GET /api/v1/orders — status?, created_from?, created_to?, limit?, before? */
    public function listOrders(array $query = [])
    {
        return $this->request('GET', '/api/v1/orders' . self::qs($query));
    }

    /** POST /api/v1/cancel-order/{ref} — pending orders only */
    public function cancelOrder($orderRef)
    {
        return $this->request('POST', '/api/v1/cancel-order/' . rawurlencode($orderRef));
    }

    /** POST /api/v1/refunds — order_ref, amount?, reason?, idempotency_key? (Stripe orders) */
    public function createRefund(array $params)
    {
        return $this->request('POST', '/api/v1/refunds', $params);
    }

    /** GET /api/v1/refunds?order_ref= */
    public function listRefunds($orderRef)
    {
        return $this->request('GET', '/api/v1/refunds?order_ref=' . rawurlencode($orderRef));
    }

    // ── Express Wallet (live key only) ──────────────────────────────────────

    /**
     * POST /api/v1/express_wallet — creates or returns a customer's permanent deposit address.
     * merchant_client_id, merchant_client_email?, merchant_client_name?, ipn_url?, success_url?, fail_url?
     */
    public function createExpressWallet(array $params)
    {
        return $this->request('POST', '/api/v1/express_wallet', $params);
    }

    /** GET /api/v1/express-wallet/deposits/{id} — confirm one deposit before crediting it */
    public function getExpressDeposit($depositId)
    {
        return $this->request('GET', '/api/v1/express-wallet/deposits/' . rawurlencode((string) $depositId));
    }

    /** GET /api/v1/express-wallet/deposits — since_id?, limit?, client_id? (oldest first) */
    public function listExpressDeposits(array $query = [])
    {
        return $this->request('GET', '/api/v1/express-wallet/deposits' . self::qs($query));
    }

    /** GET /api/v1/express-wallet/customers/{merchant_client_id} */
    public function getExpressCustomer($clientId)
    {
        return $this->request('GET', '/api/v1/express-wallet/customers/' . rawurlencode((string) $clientId));
    }

    private static function qs(array $query)
    {
        $query = array_filter($query, function ($v) { return $v !== null && $v !== ''; });
        return $query ? '?' . http_build_query($query) : '';
    }

    /**
     * Checks X-Signature (order IPN) or X-PayerNex-Signature (webhook endpoint):
     * HMAC-SHA256 of the raw body with the matching secret, lowercase hex.
     */
    public static function verifySignature($rawBody, $signature, $secret)
    {
        if ((string) $rawBody === '' || (string) $signature === '' || (string) $secret === '') {
            return false;
        }
        return hash_equals(hash_hmac('sha256', (string) $rawBody, (string) $secret), strtolower(trim((string) $signature)));
    }

    /**
     * @return array the decoded webhook body
     * @throws PayerNexException when the signature is wrong
     */
    public static function parseWebhook($rawBody, $signature, $secret)
    {
        if (!self::verifySignature($rawBody, $signature, $secret)) {
            throw new PayerNexException('Invalid PayerNex signature', 401);
        }
        $data = json_decode($rawBody, true);
        if (!is_array($data)) {
            throw new PayerNexException('Invalid webhook JSON', 400);
        }
        return $data;
    }
}
