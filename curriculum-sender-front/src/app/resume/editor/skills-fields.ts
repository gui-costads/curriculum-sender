import { Component, input } from '@angular/core';
import { FieldTree, FormField } from '@angular/forms/signals';
import { addItem, removeItem } from './list';

/** Skills, written exactly as the tailoring may use them. */
@Component({
  selector: 'app-skills-fields',
  imports: [FormField],
  template: `
    <fieldset>
      <legend>Skills</legend>
      <p class="hint">
        Escreva cada skill como quer que apareça: o ajuste só usa skills escritas exatamente assim
        (ex.: "Go" e "Golang" são diferentes).
      </p>
      <div class="skills">
        @for (skill of skills(); track $index; let i = $index) {
          <span class="skill">
            <input [attr.aria-label]="'Skill ' + (i + 1)" [formField]="skill" />
            <button
              type="button"
              class="remove-skill"
              [attr.aria-label]="'Remover skill ' + (i + 1)"
              (click)="remove(i)"
            >
              ×
            </button>
          </span>
        }
      </div>
      <button type="button" class="add-skill btn-quiet" (click)="add()">+ Skill</button>
    </fieldset>
  `,
  styles: `
    .skills {
      display: flex;
      flex-wrap: wrap;
      gap: var(--space-2);
    }
    .skill {
      display: inline-flex;
      align-items: stretch;
      border: 1px solid var(--rule);
      background: var(--paper-raised);
    }
    .skill:focus-within {
      border-color: var(--ink);
    }
    .skill input {
      width: 9rem;
      border: 0;
      font-family: var(--font-mono);
      font-size: var(--size-small);
    }
    .skill button {
      border: 0;
      border-left: 1px solid var(--rule);
      background: none;
      color: var(--ink-soft);
      padding: 0 var(--space-2);
      cursor: pointer;
    }
    .skill button:hover {
      color: var(--mark);
    }
  `,
})
export class SkillsFields {
  readonly skills = input.required<FieldTree<string[]>>();

  protected add() {
    addItem(this.skills(), '');
  }
  protected remove(i: number) {
    removeItem(this.skills(), i);
  }
}
