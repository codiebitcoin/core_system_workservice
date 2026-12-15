import stylesheet from '../../styles/setup.css';

let pending;

export function load() {
  pending ??= new Promise((resolve, reject) => {
    const link = document.createElement('link');
    link.rel = 'stylesheet';
    link.href = new URL(stylesheet, import.meta.url).href;
    link.addEventListener('load', resolve, { once: true });
    link.addEventListener('error', () => {
      link.remove();
      pending = undefined;
      reject(new Error('Could not load setup styles'));
    }, { once: true });
    document.head.appendChild(link);
  });
  return pending;
}
