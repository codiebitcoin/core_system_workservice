import stylesheet from '../../styles/console-workspace.css';
import { loadStylesheet } from '../core/stylesheet.js';

let pending;

export function load() {
  pending ??= loadStylesheet(new URL(stylesheet, import.meta.url)).catch((error) => {
    pending = undefined;
    throw error;
  });
  return pending;
}
