(() => {
  const header = document.querySelector('.header');
  if (!header) return '';
  const balEl = header.querySelector('.header__balance span:nth-child(1)');
  const curEl = header.querySelector('.header__balance span:nth-child(2)');
  const norm = (el) => ((el && el.textContent) || '').replace(/\s+/g, ' ').trim();
  const amount = norm(balEl);
  const currency = norm(curEl);
  if (!amount) return '';
  return currency ? amount + ' ' + currency : amount;
})();
