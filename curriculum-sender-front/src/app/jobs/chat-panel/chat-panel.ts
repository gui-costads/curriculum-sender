import { Component, input, output, signal } from '@angular/core';
import { FormField, form, required, submit, validate } from '@angular/forms/signals';
import { ChatMessage } from '../../api/api.models';

/** Same limit as the API (tailoring.MaxChatMessageLength). */
export const MAX_QUESTION_LENGTH = 2000;

/**
 * The chat about one tailored resume. Presentational: the page keeps the
 * conversation and talks to the API; this shows it and asks through `ask`.
 * Answers are plain text in an interpolation: nothing Claude writes is
 * turned into HTML or links.
 */
@Component({
  selector: 'app-chat-panel',
  imports: [FormField],
  templateUrl: './chat-panel.html',
  styleUrl: './chat-panel.css',
})
export class ChatPanel {
  readonly messages = input.required<ChatMessage[]>();
  readonly waiting = input(false);
  /** Why the last question got no answer; the question stays to try again. */
  readonly problem = input<string>();
  /** The conversation reached the API's limit: only a new one is possible. */
  readonly full = input(false);
  /** Cost of the conversation so far ("" before the first answer). */
  readonly spent = input('');

  readonly ask = output<string>();
  readonly retry = output<void>();
  readonly reset = output<void>();

  protected readonly suggestions = [
    'O que foi omitido do meu currículo e por quê?',
    'Algum texto reescrito diz mais do que o original?',
    'Por que essas skills foram escolhidas?',
  ];

  private readonly model = signal({ question: '' });
  protected readonly chatForm = form(this.model, (chat) => {
    required(chat.question, { message: 'Escreva uma pergunta.' });
    validate(chat.question, ({ value }) =>
      value().trim() === ''
        ? { kind: 'blank', message: 'Escreva uma pergunta.' }
        : value().length > MAX_QUESTION_LENGTH
          ? { kind: 'tooLong', message: `No máximo ${MAX_QUESTION_LENGTH} caracteres.` }
          : undefined,
    );
  });

  protected async send(event: Event) {
    event.preventDefault();
    if (this.waiting()) {
      return;
    }
    await submit(this.chatForm, async () => {
      this.ask.emit(this.model().question.trim());
      this.model.set({ question: '' });
      return undefined;
    });
  }

  protected askSuggestion(question: string) {
    if (!this.waiting()) {
      this.ask.emit(question);
    }
  }
}
