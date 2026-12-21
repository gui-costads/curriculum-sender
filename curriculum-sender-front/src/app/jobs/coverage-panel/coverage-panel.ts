import { Component, computed, input, output } from '@angular/core';
import { JobCoverage } from '../../api/api.models';

/**
 * The job's terms by where they are in the Owner's resumes. Presentational:
 * the API computes the coverage; this only shows it. The point is the gaps:
 * what the job asks for that the base resume lacks, which the Owner may add
 * to the base only if it is true (the tailoring never adds anything).
 */
@Component({
  selector: 'app-coverage-panel',
  templateUrl: './coverage-panel.html',
  styleUrl: './coverage-panel.css',
})
export class CoveragePanel {
  readonly coverage = input.required<JobCoverage>();
  /** Terms the Owner chose to hide; the API already left them out of coverage. */
  readonly ignored = input<string[]>([]);
  /** The page saves the list: this component only says what was asked. */
  readonly ignore = output<string>();
  readonly restore = output<string>();

  protected readonly empty = computed(() => {
    const c = this.coverage();
    return c.used.length + c.unused.length + c.missing.length + c.unsure.length === 0;
  });
}
