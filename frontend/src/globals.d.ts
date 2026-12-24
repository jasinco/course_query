import type {Source} from './catalog';
import type {Kept} from './storage';

declare global {
  interface Window {
    /** Set by courses.js. */
    CATALOG?: Source;
    /** Set where the page is a claude.ai artifact: it carries the state over to a new version of the page. */
    claude?: {hot?: {snapshot?(take: () => Kept): void; ready?(start: (kept?: Kept) => void): void}};
  }
}
