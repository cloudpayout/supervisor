(() => {
  const norm = (el) => ((el && el.textContent) || '').replace(/\s+/g, ' ').trim();
  const header = document.querySelector('.header');
  if (header) {
    const balEl = header.querySelector('.header__balance span:nth-child(1)');
    const curEl = header.querySelector('.header__balance span:nth-child(2)');
    const amount = norm(balEl);
    const currency = norm(curEl);
    if (amount) {
      return currency ? amount + ' ' + currency : amount;
    }
  }
  const amountEl = document.querySelector('app-header .balance .amount, .balance-amount, [class*="balance"] .amount');
  const currencyEl = document.querySelector('app-header .balance .currency, .balance-currency, [class*="balance"] .currency');
  const amount = norm(amountEl);
  const currency = norm(currencyEl);
  if (!amount) return '';
  return currency ? amount + ' ' + currency : amount;
})();
