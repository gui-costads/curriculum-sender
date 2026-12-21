import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { PageHeader } from './page-header';

@Component({
  imports: [PageHeader],
  template: `<app-page-header title="Vagas" kicker="Histórico"
    ><a href="/x">Ação</a></app-page-header
  >`,
})
class Host {}

describe('PageHeader', () => {
  it('shows the title as the page heading, the kicker and the projected actions', async () => {
    const fixture = TestBed.createComponent(Host);
    await fixture.whenStable();
    const page = fixture.nativeElement as HTMLElement;

    expect(page.querySelector('h2')?.textContent?.trim()).toBe('Vagas');
    expect(page.textContent).toContain('Histórico');
    expect(page.querySelector('a')?.textContent).toBe('Ação');
  });
});
