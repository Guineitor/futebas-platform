import type { SocialPost } from './social.model';

export const DEFAULT_POSTS: readonly SocialPost[] = [
  {
    id: 'post-1',
    title: 'Quem leva a bola?',
    caption: 'O jogo começa muito antes do apito. Quando cada função tem dona — a bola, o aluguel, o caixa e o apito — a pelada vira clube. Qual tarefa mais escapa na sua equipe?',
    topic: 'Gestão do time',
    channel: 'Instagram + WhatsApp',
    status: 'published',
    scheduledAt: '',
    createdAt: 'Referência de conteúdo'
  },
  {
    id: 'post-2',
    title: 'Rumo ao Brasil 2027',
    caption: 'De 24 de junho a 25 de julho de 2027, o Brasil recebe a Copa do Mundo Feminina. Uma janela histórica para organizar, financiar e dar visibilidade ao futebol feminino de base. Conteúdo editorial independente do torneio.',
    topic: 'Copa 2027',
    channel: 'Instagram',
    status: 'published',
    scheduledAt: '',
    createdAt: 'Referência de conteúdo'
  },
  {
    id: 'post-3',
    title: 'Caixa aberto, confiança inteira',
    caption: 'Aluguel do campo não deveria morar na memória de uma pessoa. Ideia para pauta: prestação de contas simples, rateio transparente e saldo separado da conta pessoal.',
    topic: 'Gestão do time',
    channel: 'LinkedIn + WhatsApp',
    status: 'draft',
    scheduledAt: '',
    createdAt: 'Rascunho editorial'
  }
];

const CAPTIONS: Record<string, string[]> = {
  'Futebol feminino': [
    'Futebol feminino não precisa apenas de aplauso: precisa de estrutura que funcione. Campo alugado em dia, caixa transparente e tarefas divididas também são jogo. Sua equipe já faz assim?',
    'Cada pelada que vira organização abre espaço para mais minas jogarem. Menos improviso fora de campo, mais energia dentro dele. Marque alguém que cuida do seu time.'
  ],
  'Copa 2027': [
    'De 24 de junho a 25 de julho de 2027, o Brasil recebe a Copa do Mundo Feminina. Enquanto a contagem avança, o legado começa nos campos de bairro: quem organiza, financia e apoia o futebol feminino local?',
    'O Brasil 2027 está no calendário. A pergunta para hoje é simples: como o nosso time amador pode transformar entusiasmo em rotina, caixa saudável e mais oportunidades?'
  ],
  'Gestão do time': [
    'Aluguel do campo, caixa da equipe e bola certa em mão certa: pequenas responsabilidades sustentam o jogo inteiro. Qual dessas tarefas mais pesa hoje na sua organização?',
    'Tesoureira não é banco, presidente não é agenda e quem leva a bola não precisa ser o mesmo toda semana. Organização boa distribui responsabilidade.'
  ],
  'Bastidores': [
    'Antes do placar existe uma mesa cheia de mensagens, comprovantes e combinados. Mostrar esse bastidor também valoriza o futebol que acontece toda semana.',
    'Nem todo lance entra na súmula, mas sustenta o time. Bastidores da nossa rotina: organização, afeto e muita conversa no WhatsApp.'
  ]
};

export function buildCaptionSuggestion(topic: string, variant: number): string {
  const list = CAPTIONS[topic] ?? CAPTIONS['Futebol feminino'];
  return list[variant % list.length];
}
