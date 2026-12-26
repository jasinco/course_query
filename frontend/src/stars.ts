import {own} from './own';

/** The courses that the user wants to find again. */
export const stars = own('stars');
export const starred = (code: string) => !!stars.of(code);
export const setStar = (code: string, on: boolean) => stars.set(code, on ? '1' : '');
