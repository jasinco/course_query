import {createSignal} from 'solid-js';
import {courseOf, type Course} from './catalog';
import type {Subject} from './odds';
import {planned, rankOf, shared} from './plan';

/** A ranking that AI agents work on, apart from the user's own. It only counts once the user has pulled it. The server keeps
    it, and works out what a pull would give (proposal.go). */
export interface Proposal {
  semester: string;
  rev: number;
  /** open while it waits for the user */
  state: 'none' | 'open' | 'pulled' | 'dismissed';
  wishes: string[];
  /** Why a course is there, by its code. */
  reasons: Record<string, string>;
  note: string;
  /** The timetable after pulling all of it. */
  after: {courses: string[]; wishes: string[]; required: string[]};
}
export const [proposal, setProposal] = createSignal<Proposal | null>(null);
/** The proposal, while there is something to decide. */
export const offer = () => { const p = proposal(); return p?.state === 'open' ? p : null; };
/** The chances after a pull. */
export const [offered, setOffered] = createSignal<Subject[]>([]);

/** The settled courses that a proposed one would clash with. */
export const against = (c: Course) => planned().filter(o => o.code !== c.code && !rankOf(o.code) && !rankOf(c.code) && shared(o, c).length > 0);
/** The user's choices that the proposal does not mention. A pull keeps them, as the last ones. */
export const leftOut = (p: Proposal) => p.after.wishes.filter(code => !p.wishes.includes(code)).map(code => courseOf(code)?.name ?? code);
