// Session persistence types
export interface SessionOutputLine {
  text: string;
  stream: string; // "stdout" | "stderr" | "trimmed"
}

export interface SessionEntry {
  id: string;
  timestamp: string;
  tab: string; // "terminal" | "golem"
  command: string;
  output: SessionOutputLine[];
  exit_code: number;
  duration: string;
  source: string; // "manual" | "cantrip:{name}" | "golem:{action}"
  trimmed?: boolean;
}

export interface RepoSession {
  repo_path: string;
  repo_id: string;
  entries: SessionEntry[];
  active_tab?: string;
  scroll_pos?: number;
  updated_at: string;
}
