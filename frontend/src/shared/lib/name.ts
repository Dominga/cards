import type { PublicUser } from '@/shared/api/types';

/** The users of both lists, each once; the first list names them. */
export function unionUsers(a: PublicUser[], b: PublicUser[]): PublicUser[] {
  return [...a, ...b.filter((user) => !a.some((known) => known.id === user.id))];
}

/** The first letters of the words of a name, for an avatar: "Alex Modyanov" → "AM". */
export function initials(name: string): string {
  return name
    .split(/\s+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((part) => part[0]?.toUpperCase() ?? '')
    .join('');
}

/** What a user is called on the screen: their name, or the user name when there is none. */
export function userName(user: PublicUser): string {
  return user.display_name || user.username;
}
