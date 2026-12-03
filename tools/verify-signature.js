#!/usr/bin/env node
// Checks a PayerNex signature by hand.
//   node verify-signature.js <secret> <file-with-raw-body> <signature-from-header>
// Prints the expected signature and whether it matches.
'use strict';
const crypto = require('crypto');
const fs = require('fs');

const [secret, file, sig] = process.argv.slice(2);
if (!secret || !file) {
  console.error('usage: node verify-signature.js <secret> <body-file> [signature]');
  process.exit(2);
}
const raw = fs.readFileSync(file);
const expected = crypto.createHmac('sha256', secret).update(raw).digest('hex');
console.log('expected:', expected);
if (sig) {
  const got = String(sig).trim().toLowerCase();
  const ok = got.length === expected.length && crypto.timingSafeEqual(Buffer.from(got), Buffer.from(expected));
  console.log(ok ? 'MATCH' : 'NO MATCH (check: raw body bytes, the right secret, the right header)');
  process.exit(ok ? 0 : 1);
}
