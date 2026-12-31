import type { InstructionsReport, InstructionFindingKind } from '../../api/client';
import { DataTable, type DataColumn } from '../../skins/primitives/DataTable';
import { FileName, FindingKinds, ToolBadges } from './cells';
import { aboutTokens, LOADS_LABELS, userFileRows, type FileRow } from './instructionRows';
import { useSelectableRows } from './useSelectableRows';

export const USER_FILES_LABEL = 'Your instructions';
export const NO_USER_FILES = 'No instruction files of your own';
export const NO_FILES_OF_KIND = 'None of your files has this finding';

export interface UserFilesTableProps {
  report: InstructionsReport;
  kind: InstructionFindingKind | null;
  selected: string | null;
  onSelect: (id: string) => void;
  onOpenFile: (id: string) => void;
}

const columns = (onOpenFile: (id: string) => void): DataColumn<FileRow>[] => [
  { id: 'tool', header: 'Tool', cell: ({ file }) => <span className="block w-[4.5rem]"><ToolBadges tools={file.tools} /></span> },
  {
    id: 'file',
    header: 'File',
    grow: true,
    title: ({ file }) => `${file.dir}/${file.name}`,
    cell: ({ file }) => (
      <span className="arc-wt-lines block min-w-0">
        <span className="flex min-w-0">
          <FileName name={file.name} id={file.id} onOpenFile={onOpenFile} />
        </span>
        <span className="block truncate text-[11.5px] font-normal text-[var(--arc-text-muted)]">{file.dir}</span>
      </span>
    ),
  },
  { id: 'loads', header: 'Loads', cell: ({ file }) => <span className="block w-[4.5rem] truncate">{LOADS_LABELS[file.loads]}</span> },
  {
    id: 'tokens',
    header: 'Tokens',
    numeric: true,
    cell: ({ file }) => <span className="block w-[5.5rem] whitespace-nowrap">{aboutTokens(file.tokens)}</span>,
  },
  { id: 'findings', header: 'Findings', cell: ({ findings }) => <FindingKinds findings={findings} /> },
];

/** The user's own instruction files, the ones with findings first. */
export function UserFilesTable({ report, kind, selected, onSelect, onOpenFile }: Readonly<UserFilesTableProps>) {
  const rows = userFileRows(report, kind);
  const rowProps = useSelectableRows(rows.map(({ file }) => file.id), selected, onSelect);
  return (
    <DataTable
      label={USER_FILES_LABEL}
      columns={columns(onOpenFile)}
      rows={rows}
      rowKey={({ file }) => file.id}
      isSelected={({ file }) => file.id === selected}
      rowProps={({ file }) => rowProps(file.id)}
      empty={kind === null ? NO_USER_FILES : NO_FILES_OF_KIND}
    />
  );
}
