import { toolbarToggle } from '../lib/controls';

const PILL = '!h-7 !gap-1.5 !px-2.5 !text-[11px]';

interface Choice<T> {
  value: T;
  label: string;
}

interface ChoicePillsProps<T> {
  label: string;
  choices: ReadonlyArray<Choice<T>>;
  selected: T | null;
  onSelect: (value: T) => void;
}

/** A row of toggles of which one is pressed. */
export function ChoicePills<T extends string | number>({ label, choices, selected, onSelect }: Readonly<ChoicePillsProps<T>>) {
  return (
    <div role="group" aria-label={label} className="flex flex-wrap items-center gap-1">
      {choices.map((choice) => (
        <button
          key={choice.value}
          type="button"
          aria-pressed={choice.value === selected}
          onClick={() => onSelect(choice.value)}
          className={`${toolbarToggle(choice.value === selected)} ${PILL}`}
        >
          {choice.label}
        </button>
      ))}
    </div>
  );
}
