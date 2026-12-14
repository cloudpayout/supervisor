(() => {
  const norm = (el) => ((el && el.textContent) || '').replace(/\s+/g, ' ').trim();
  const el = document.querySelector('span[data-balance]');
  if (!el) return '';
  if (el.children && el.children.length >= 3) {
    const integer = norm(el.children[0]);
    const decimal = norm(el.children[2]);
    if (integer !== '' && decimal !== '') {
      const extra = [...el.children]
        .slice(3)
        .map((c) => norm(c))
        .filter(Boolean)
        .join(' ');
      return extra ? integer + '.' + decimal + ' ' + extra : integer + '.' + decimal;
    }
  }
  return norm(el);
})();
