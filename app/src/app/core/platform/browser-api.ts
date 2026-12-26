export interface InstallPromptEvent extends Event {
  prompt(): Promise<void>;
}

export interface ContactPickerEntry {
  name?: string[];
  tel?: string[];
  email?: string[];
}

export interface ContactPickerNavigator extends Navigator {
  contacts: {
    select(properties: string[], options: { multiple: boolean }): Promise<ContactPickerEntry[]>;
  };
}

export function isInstallPromptEvent(event: Event): event is InstallPromptEvent {
  return 'prompt' in event && typeof (event as Partial<InstallPromptEvent>).prompt === 'function';
}
