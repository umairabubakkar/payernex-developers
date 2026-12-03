<?php
require __DIR__ . '/bootstrap.php';
$user = db()->query("SELECT * FROM users WHERE id = '42'")->fetch(PDO::FETCH_ASSOC);
$invoice = db()->query('SELECT * FROM invoices WHERE id = 1001')->fetch(PDO::FETCH_ASSOC);
?><!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
  <title>PayerNex PHP example</title>
  <style>
    body { font: 16px/1.5 system-ui, sans-serif; max-width: 560px; margin: 40px auto; padding: 0 16px; }
    .card { border: 1px solid #e5e7eb; border-radius: 12px; padding: 20px; margin: 16px 0; }
    button { font: inherit; padding: 10px 16px; border-radius: 8px; border: 0; background: #111; color: #fff; cursor: pointer; }
  </style>
</head>
<body>
  <h1>PHP example</h1>
  <div class="card">
    <h2>Invoice #<?= h($invoice['id']) ?>: <?= h(number_format((float) $invoice['total'], 2)) ?> <?= h($invoice['currency']) ?></h2>
    <?php if ($invoice['paid']): ?>
      <p><strong>Paid</strong> (<?= h($invoice['transaction_id']) ?>)</p>
    <?php else: ?>
      <form method="post" action="pay.php"><input type="hidden" name="invoice" value="1001"><button>Pay with PayerNex</button></form>
    <?php endif; ?>
  </div>
  <div class="card">
    <h2>Balance: <span id="balance"><?= h(number_format((float) $user['balance'], 2)) ?></span> USD</h2>
    <button type="button" id="add">Add funds with crypto</button>
  </div>
  <script src="payernex-express.js"></script>
  <script>
    document.getElementById('add').onclick = function () {
      fetch('add-funds.php', { method: 'POST' }).then(function (r) { return r.json(); }).then(function (d) {
        if (!d.order_url) return alert(d.error || 'Not available right now');
        PayerNexExpress.open({
          url: d.order_url, mode: 'popup',
          onPaid: function () { setTimeout(function () { location.reload(); }, 3000); },
          onClose: function () { location.reload(); }
        });
      });
    };
  </script>
</body>
</html>
