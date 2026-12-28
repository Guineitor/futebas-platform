import { Component, output, signal } from '@angular/core';
import { LucideLogOut, LucidePlus } from '@lucide/angular';
import { Team } from '../../core/team/team.model';
import { CreateRachaForm } from '../rachas/create-racha-form/create-racha-form';

@Component({
  selector: 'app-settings',
  imports: [CreateRachaForm, LucideLogOut, LucidePlus],
  templateUrl: './settings.html',
  styleUrl: './settings.css'
})
export class Settings {
  readonly logoutRequested = output<void>();
  readonly rachaCreated = output<Team>();

  private readonly createOpenState = signal(false);
  readonly createOpen = this.createOpenState.asReadonly();

  protected toggleCreateForm(): void {
    this.createOpenState.update((open) => !open);
  }

  protected onCreated(team: Team): void {
    this.createOpenState.set(false);
    this.rachaCreated.emit(team);
  }
}
