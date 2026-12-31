import { request } from './request';
import type { EditorResponse, OpenInEditorRequest } from './types/editor';

export const editorApi = {
  /** Open a linked worktree of a repo in the editor, wherever it lies. */
  openWorktreeInEditor(id: string, path: string): Promise<EditorResponse> {
    const body: OpenInEditorRequest = { path };
    return request<EditorResponse>(`/repos/${encodeURIComponent(id)}/worktrees/open-in-editor`, {
      method: 'POST',
      body: JSON.stringify(body),
    });
  },
  /** Open a repo in the editor, or the file or directory at `path` inside it. */
  openRepoInEditor(id: string, path?: string): Promise<EditorResponse> {
    const body: OpenInEditorRequest | undefined = path ? { path } : undefined;
    return request<EditorResponse>(`/repos/${encodeURIComponent(id)}/open-in-editor`, {
      method: 'POST',
      body: body && JSON.stringify(body),
    });
  },
};
