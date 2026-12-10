import { useState } from 'react';

/**
 * The text of an input that is saved when it loses focus: the user's while
 * they type, the server's otherwise.
 */
export function useDraft(server: string) {
  const [draft, setDraft] = useState(server);
  const [seen, setSeen] = useState(server);
  const [editing, setEditing] = useState(false);

  // The server may replace the text while the user is elsewhere, but not while they type.
  if (server !== seen) {
    setSeen(server);
    if (!editing) setDraft(server);
  }

  return {
    draft,
    setDraft,
    onFocus: () => setEditing(true),
    onBlur: () => setEditing(false),
  };
}
