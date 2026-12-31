import { beforeEach, describe, expect, it, vi } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { toast } from 'sonner';
import { OPEN_IN_EDITOR_LABEL, OpenInEditorButton } from './OpenInEditorButton';

vi.mock('sonner', () => ({ toast: { success: vi.fn(), error: vi.fn() } }));

const button = (name: string = OPEN_IN_EDITOR_LABEL) => screen.getByRole('button', { name });

describe('OpenInEditorButton', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it.each([
    { name: 'labelled', iconOnly: false, text: OPEN_IN_EDITOR_LABEL },
    { name: 'icon only', iconOnly: true, text: '' },
  ])('is named and titled when $name', ({ iconOnly, text }) => {
    render(<OpenInEditorButton open={vi.fn()} iconOnly={iconOnly} />);

    expect(button()).toHaveTextContent(new RegExp(`^${text}$`));
    expect(button()).toHaveAttribute('title', OPEN_IN_EDITOR_LABEL);
    expect(button().querySelector('svg')).not.toBeNull();
  });

  it('names its target and takes the caller\'s classes', () => {
    render(<OpenInEditorButton open={vi.fn()} target="arcanum" className="mine" iconClassName="big" />);

    const named = button(`${OPEN_IN_EDITOR_LABEL}: arcanum`);
    expect(named).toHaveClass('mine');
    expect(named.querySelector('svg')).toHaveClass('big');
  });

  it('runs the open action and names the editor, without clicking what is under it', async () => {
    const user = userEvent.setup();
    const open = vi.fn().mockResolvedValue({ editor: 'zed' });
    const underneath = vi.fn();
    render(<div onClick={underneath}><OpenInEditorButton open={open} /></div>);

    await user.click(button());

    expect(open).toHaveBeenCalledOnce();
    expect(underneath).not.toHaveBeenCalled();
    await waitFor(() => expect(toast.success).toHaveBeenCalledWith('Opened in zed'));
  });

  it('shows why it could not open', async () => {
    const user = userEvent.setup();
    render(<OpenInEditorButton open={vi.fn().mockRejectedValue(new Error('no usable editor'))} />);

    await user.click(button());

    await waitFor(() => expect(toast.error).toHaveBeenCalledWith('Failed to open in editor: no usable editor'));
    expect(button()).toBeEnabled();
  });

  it('cannot be clicked twice while opening', async () => {
    const user = userEvent.setup();
    const open = vi.fn().mockReturnValue(new Promise(() => undefined));
    render(<OpenInEditorButton open={open} />);

    await user.click(button());
    await user.click(button());

    expect(button()).toBeDisabled();
    expect(open).toHaveBeenCalledOnce();
  });
});
