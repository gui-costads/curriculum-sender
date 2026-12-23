import { Component, computed, input, linkedSignal, output } from '@angular/core';
import { FormField, applyEach, form, validate } from '@angular/forms/signals';
import { AddedHighlight, Additions, Suggestion } from '../../api/api.models';

/** Same limits as the API (resume.MaxAddedSkill and MaxAddedHighlight). */
const MAX_SKILL = 100;
const MAX_HIGHLIGHT = 500;

/**
 * What the chat suggests adding to the base resume. Presentational: the
 * Owner checks, edits and confirms each text here; the page saves it. This
 * review is what makes a text written by an LLM the Owner's own fact.
 */
@Component({
  selector: 'app-additions-panel',
  imports: [FormField],
  templateUrl: './additions-panel.html',
  styleUrl: './additions-panel.css',
})
export class AdditionsPanel {
  readonly suggestions = input.required<Suggestion[]>();
  readonly saving = input(false);
  readonly problem = input<string>();
  readonly details = input<string[]>([]);
  /** The ResumeVersion the additions became; undefined until saved. */
  readonly savedVersion = input<number>();
  readonly generating = input(false);

  readonly add = output<Additions>();
  readonly generate = output<void>();

  // linkedSignal: editable, and starts over when new suggestions arrive.
  // What the Owner did not say starts unchecked: keeping it is a choice.
  private readonly model = linkedSignal(() =>
    this.suggestions().map((s) => ({
      selected: s.unstated.length === 0,
      text: s.text,
      limit: s.experience ? MAX_HIGHLIGHT : MAX_SKILL,
    })),
  );
  protected readonly items = form(this.model, (list) => {
    applyEach(list, (item) => {
      validate(item.text, ({ value, valueOf }) =>
        value().trim().length > valueOf(item.limit)
          ? { kind: 'tooLong', message: `No máximo ${valueOf(item.limit)} caracteres.` }
          : undefined,
      );
    });
  });

  private readonly chosen = computed<Additions>(() => {
    const skills: string[] = [];
    const highlights: AddedHighlight[] = [];
    this.model().forEach((item, i) => {
      const text = item.text.trim();
      const experience = this.suggestions()[i].experience;
      if (!item.selected || !text) {
        return;
      }
      if (experience) {
        highlights.push({ text, experience });
      } else {
        skills.push(text);
      }
    });
    return { skills, highlights };
  });

  protected readonly canAdd = computed(
    () =>
      !this.saving() &&
      this.items().valid() &&
      this.chosen().skills.length + this.chosen().highlights.length > 0,
  );

  protected confirm() {
    if (this.canAdd()) {
      this.add.emit(this.chosen());
    }
  }
}
