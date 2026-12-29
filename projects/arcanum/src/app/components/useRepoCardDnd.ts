import { useRef } from 'react';
import { useDrag, useDrop } from 'react-dnd';
import type { RepoCardProps } from './repoCardTypes';

/** Drag-and-drop wiring shared by every card style. */
export function useRepoCardDnd({ repo, index, moveRepo, onDrop, isDndEnabled }: Pick<RepoCardProps, 'repo' | 'index' | 'moveRepo' | 'onDrop' | 'isDndEnabled'>) {
  const ref = useRef<HTMLDivElement>(null);

  const [{ isDragging }, drag, preview] = useDrag({
    type: 'REPO_CARD',
    item: { id: repo.id, index },
    canDrag: () => !!isDndEnabled,
    collect: (monitor) => ({
      isDragging: monitor.isDragging(),
    }),
    end: () => { onDrop?.(); },
  });

  const [{ isOver }, drop] = useDrop({
    accept: 'REPO_CARD',
    canDrop: () => !!isDndEnabled,
    hover: (item: { id: string; index: number }) => {
      if (!ref.current || item.index === index) return;
      moveRepo(item.index, index);
      item.index = index;
    },
    collect: (monitor) => ({
      isOver: monitor.isOver(),
    }),
  });

  preview(drop(ref));
  return { ref, drag, isDragging, isOver };
}
