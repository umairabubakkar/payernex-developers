/*!
 * PayerNex Express Checkout widget (no dependencies, ~3 KB).
 *
 * Opens an Express Wallet page (the `order_url` your SERVER got from
 * POST /api/v1/express_wallet) in a popup or an iframe modal, and tells you
 * when a deposit arrives.
 *
 *   PayerNexExpress.open({
 *     url: data.order_url,          // from your server, never build it yourself
 *     mode: 'popup',                // 'popup' (default) or 'iframe'
 *     onPaid: function (d) { ... }, // { deposit_id, amount, token, credited_amount }
 *     onClose: function () { ... }
 *   });
 *
 * onPaid is a UX hint only: refresh the balance FROM YOUR SERVER. Credit the
 * customer only from the signed express_wallet.paid webhook on your server.
 *
 * MIT License.
 */
(function (root) {
  'use strict';

  var ORIGIN = 'https://payernex.com';
  var current = null;

  function css(el, styles) { for (var k in styles) el.style[k] = styles[k]; return el; }

  function closeModal() {
    if (!current) return;
    if (current.modal && current.modal.parentNode) current.modal.parentNode.removeChild(current.modal);
    if (current.popup && !current.popup.closed) { try { current.popup.close(); } catch (e) {} }
    window.removeEventListener('message', current.listener);
    if (current.timer) clearInterval(current.timer);
    document.removeEventListener('keydown', current.onKey);
    var cb = current.onClose;
    current = null;
    if (cb) cb();
  }

  function openIframe(url) {
    var modal = css(document.createElement('div'), {
      position: 'fixed', inset: '0', background: 'rgba(15,17,21,.6)', zIndex: '2147483000',
      display: 'flex', alignItems: 'center', justifyContent: 'center', padding: '16px'
    });
    modal.setAttribute('role', 'dialog');
    modal.setAttribute('aria-modal', 'true');
    modal.setAttribute('aria-label', 'Pay with crypto');
    var box = css(document.createElement('div'), {
      position: 'relative', width: '100%', maxWidth: '460px', height: 'min(760px, 100%)',
      background: '#fff', borderRadius: '16px', overflow: 'hidden', boxShadow: '0 20px 60px rgba(0,0,0,.35)'
    });
    var close = css(document.createElement('button'), {
      position: 'absolute', top: '8px', right: '8px', width: '32px', height: '32px', border: '0',
      borderRadius: '50%', background: 'rgba(0,0,0,.06)', cursor: 'pointer', fontSize: '18px', zIndex: '1'
    });
    close.type = 'button';
    close.setAttribute('aria-label', 'Close');
    close.textContent = '×';
    close.onclick = closeModal;
    var frame = css(document.createElement('iframe'), { width: '100%', height: '100%', border: '0', display: 'block' });
    frame.src = url + (url.indexOf('?') === -1 ? '?' : '&') + 'embed=1';
    frame.title = 'Pay with crypto';
    frame.setAttribute('allow', 'clipboard-write');
    box.appendChild(close);
    box.appendChild(frame);
    modal.appendChild(box);
    modal.addEventListener('click', function (e) { if (e.target === modal) closeModal(); });
    document.body.appendChild(modal);
    return modal;
  }

  function openPopup(url) {
    var w = 460, h = 760;
    var left = Math.max(0, (window.screenX || 0) + ((window.outerWidth || w) - w) / 2);
    var top = Math.max(0, (window.screenY || 0) + ((window.outerHeight || h) - h) / 2);
    return window.open(url, 'payernex_express',
      'width=' + w + ',height=' + h + ',left=' + Math.round(left) + ',top=' + Math.round(top) + ',menubar=no,toolbar=no');
  }

  function open(opts) {
    opts = opts || {};
    var url = String(opts.url || '');
    // Only ever open PayerNex Express pages.
    if (url.indexOf(ORIGIN + '/express/') !== 0) throw new Error('PayerNexExpress: url must be the order_url from the API');
    if (current) closeModal();

    current = { onClose: opts.onClose || null };
    current.listener = function (e) {
      if (e.origin !== ORIGIN || !e.data || typeof e.data !== 'object') return;
      if (e.data.type === 'payernex:express_wallet.paid' && opts.onPaid) {
        opts.onPaid({
          deposit_id: e.data.deposit_id, amount: e.data.amount,
          token: e.data.token, credited_amount: e.data.credited_amount
        });
      } else if (e.data.type === 'payernex:express_wallet.close') {
        closeModal();
      }
    };
    window.addEventListener('message', current.listener);
    current.onKey = function (e) { if (e.key === 'Escape' && current && current.modal) closeModal(); };
    document.addEventListener('keydown', current.onKey);

    if ((opts.mode || 'popup') === 'popup') {
      var popup = openPopup(url);
      if (popup) {
        current.popup = popup;
        // Notice when the customer closes the popup window.
        current.timer = setInterval(function () { if (popup.closed) closeModal(); }, 800);
        return;
      }
      // Popup blocked: fall back to the iframe modal.
    }
    current.modal = openIframe(url);
  }

  root.PayerNexExpress = { open: open, close: closeModal };
})(typeof window !== 'undefined' ? window : this);
