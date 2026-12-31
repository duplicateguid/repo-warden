import { describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { OpenSurfaces } from '../../skins/primitives/Surface';
import { WeightBudgetField } from './WeightBudgetField';

const LABEL = 'Instruction weight budget';

function renderField(saved?: number) {
  const saveConfig = vi.fn().mockResolvedValue(null);
  render(
    <OpenSurfaces>
      <WeightBudgetField saved={saved} saveConfig={saveConfig} />
    </OpenSurfaces>,
  );
  return { saveConfig, field: screen.getByLabelText(LABEL) };
}

describe('WeightBudgetField', () => {
  it('shows the default when the config has none', () => {
    expect(renderField().field).toHaveValue(8000);
  });

  it.each([
    ['a new budget', '12000', 12000],
    ['a budget below the floor', '10', 1000],
  ])('saves %s when left', async (_name, typed, budget) => {
    const { saveConfig, field } = renderField(8000);
    fireEvent.change(field, { target: { value: typed } });
    fireEvent.blur(field);
    await waitFor(() => expect(saveConfig).toHaveBeenCalledWith({ instructions: { weight_budget_tokens: budget } }));
  });

  it.each([
    ['nothing', ''],
    ['the saved value', '8000'],
  ])('keeps the saved value and saves nothing for %s', async (_name, typed) => {
    const { saveConfig, field } = renderField(8000);
    fireEvent.change(field, { target: { value: '9' } });
    fireEvent.change(field, { target: { value: typed } });
    fireEvent.blur(field);
    await waitFor(() => expect(field).toHaveValue(8000));
    expect(saveConfig).not.toHaveBeenCalled();
  });

  it('commits on Enter, and saves nothing when left untouched', async () => {
    const { saveConfig, field } = renderField(8000);
    fireEvent.blur(field);
    expect(saveConfig).not.toHaveBeenCalled();

    field.focus();
    fireEvent.change(field, { target: { value: '9000' } });
    fireEvent.keyDown(field, { key: 'Enter' });
    await waitFor(() => expect(saveConfig).toHaveBeenCalledTimes(1));
  });
});
