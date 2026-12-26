export interface DayPlan {
  day: number;
  phase: string;
  focus: string;
  human: string[];
  agents: string;
  deliverable: string;
  commitment: string;
  tasks: string[];
}

export interface Department {
  name: string;
  owner: string;
  now: string;
  next: string;
}
