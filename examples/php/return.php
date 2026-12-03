<?php
// success_url: opening it proves nothing, so ask the API if the webhook hasn't arrived yet.
require __DIR__ . '/bootstrap.php';
$st = db()->prepare('SELECT * FROM invoices WHERE id = ?');
$st->execute([(int) ($_GET['invoice'] ?? 0)]);
$invoice = $st->fetch(PDO::FETCH_ASSOC);
if ($invoice && !$invoice['paid'] && $invoice['order_ref']) {
    try { apply_paid_order($invoice, $pnx->getOrder($invoice['order_ref']), null); } catch (Throwable $e) {}
    $st->execute([(int) $invoice['id']]);
    $invoice = $st->fetch(PDO::FETCH_ASSOC);
}
$paid = $invoice && $invoice['paid'];
?><!doctype html>
<meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<?php if (!$paid): ?><meta http-equiv="refresh" content="4"><?php endif; ?>
<title>Payment status</title>
<body style="font:16px/1.5 system-ui,sans-serif;max-width:560px;margin:40px auto;padding:0 16px">
<h1><?= $paid ? 'Payment received' : 'Confirming your payment…' ?></h1>
<p><a href="index.php">Back</a></p>
</body>
