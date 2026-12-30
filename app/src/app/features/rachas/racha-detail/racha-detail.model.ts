import type { Team } from '../../../core/team/team.model';

export interface BallHolder {
  kind: 'member' | 'external';
  id: string;
  name: string;
}

export interface TeamWithBallHolder extends Team {
  ballHolder?: BallHolder | null;
}

export interface ExternalParticipant {
  id: string;
  teamId: string;
  nickname: string;
  active: boolean;
  createdAt: string;
}

export interface TeamMemberOption {
  id: string;
  name: string;
}

export interface SetBallHolderRequest {
  userId: string | null;
  externalId: string | null;
}
