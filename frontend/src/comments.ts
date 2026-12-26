import {own} from './own';

/** What the user has written about courses. It is for their eyes only, so a copied list leaves it out. */
export const comments = own('comments');
export const commentOn = comments.of;
/** The longest comment that the server takes. */
export const MOST = 500;
/** Every letter typed comes here. */
export const comment = (code: string, typed: string) => comments.set(code, typed.trim());
