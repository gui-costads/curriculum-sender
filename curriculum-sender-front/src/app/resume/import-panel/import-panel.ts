import { Component, input, output, signal } from '@angular/core';

/**
 * Picks the PDF/DOCX files to import. It only collects them and hands them
 * over (output): checking limits and calling the API is the page's job.
 */
@Component({
  selector: 'app-import-panel',
  template: `
    <section class="panel" aria-labelledby="import-title">
      <h3 id="import-title">Importar de PDF ou DOCX</h3>
      <p class="hint">
        Até 5 arquivos de até 10 MiB. O conteúdo de todos vira um rascunho no editor abaixo; nada é
        salvo até você revisar e clicar em Salvar.
      </p>
      <div class="row">
        <input
          id="files"
          type="file"
          multiple
          accept=".pdf,.docx,application/pdf,application/vnd.openxmlformats-officedocument.wordprocessingml.document"
          (change)="select($event)"
        />
        <button type="button" class="import btn" [disabled]="busy()" (click)="send.emit(files())">
          Importar
        </button>
      </div>
      @if (busy()) {
        <p role="status" class="working">
          Lendo os arquivos com o Claude… pode levar cerca de um minuto.
        </p>
      }
    </section>
  `,
  styles: `
    input[type='file'] {
      flex: 1 1 16rem;
      font-family: var(--font-mono);
      font-size: var(--size-small);
    }
  `,
})
export class ImportPanel {
  readonly busy = input(false);
  /** The chosen files, when the Owner clicks Importar. */
  readonly send = output<File[]>();

  protected readonly files = signal<File[]>([]);

  protected select(event: Event) {
    this.files.set([...((event.target as HTMLInputElement).files ?? [])]);
  }
}
