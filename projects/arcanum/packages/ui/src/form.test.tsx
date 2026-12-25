import { useEffect } from 'react';
import { describe, expect, it } from 'vitest';
import { render, screen } from '@testing-library/react';
import { useForm } from 'react-hook-form';
import { Form, FormControl, FormDescription, FormField, FormItem, FormLabel, FormMessage, useFormField } from './form';

type Values = { name: string };

function FieldHost({ withError = false, withFallbackMessage = false }: { withError?: boolean; withFallbackMessage?: boolean }) {
  const form = useForm<Values>({ defaultValues: { name: '' } });

  useEffect(() => {
    if (withError) {
      form.setError('name', { type: 'manual', message: 'Name is required' });
    }
  }, [form, withError]);

  return (
    <Form {...form}>
      <form>
        <FormField
          control={form.control}
          name="name"
          render={({ field }) => (
            <FormItem>
              <FormLabel>Name</FormLabel>
              <FormControl>
                <input aria-label="Name input" {...field} />
              </FormControl>
              <FormDescription>Enter your display name.</FormDescription>
              <FormMessage>{withFallbackMessage ? 'Looks good' : null}</FormMessage>
            </FormItem>
          )}
        />
      </form>
    </Form>
  );
}

describe('form components', () => {
  it('wires labels, descriptions, messages, ids, and invalid state from react-hook-form', async () => {
    render(<FieldHost withError />);

    const input = screen.getByLabelText('Name') as HTMLInputElement;
    const message = await screen.findByText('Name is required');
    const description = screen.getByText('Enter your display name.');
    expect(input).toHaveAttribute('aria-invalid', 'true');
    expect(input.id).toMatch(/-form-item$/);
    expect(description.id).toBe(`${input.id}-description`);
    expect(message.id).toBe(`${input.id}-message`);
    expect(input).toHaveAttribute('aria-describedby', `${description.id} ${message.id}`);
    expect(screen.getByText('Name')).toHaveAttribute('for', input.id);
    expect(screen.getByText('Name')).toHaveAttribute('data-error', 'true');
  });

  it('uses description-only aria-describedby and children as a fallback message without errors', () => {
    render(<FieldHost withFallbackMessage />);

    const input = screen.getByLabelText('Name');
    const description = screen.getByText('Enter your display name.');
    expect(input).toHaveAttribute('aria-invalid', 'false');
    expect(input).toHaveAttribute('aria-describedby', description.id);
    expect(screen.getByText('Looks good')).toBeInTheDocument();
  });

  it('throws when useFormField is rendered outside form field context', () => {
    function BadConsumer() {
      useFormField();
      return null;
    }

    expect(() => render(<BadConsumer />)).toThrow();
  });
});
