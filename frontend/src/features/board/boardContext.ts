import { createContext, useContext } from 'react';

/** What every part of a board page needs: the board it shows and how a card is opened. */
export type BoardActions = {
  boardId: number;
  openCard: (cardId: number) => void;
};

export const BoardContext = createContext<BoardActions | null>(null);

/** The board the component is shown on. */
export function useBoardActions(): BoardActions {
  const actions = useContext(BoardContext);
  if (!actions) throw new Error('This component is only shown on a board page');
  return actions;
}
