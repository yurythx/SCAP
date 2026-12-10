// Conteúdo institucional do SCAP: o que a sigla significa, o que o produto
// faz e o que ainda vai fazer. A lista de módulos acompanha o roadmap
// (docs/ROADMAP_SCAP.md): quando uma fase muda de estágio, muda aqui na
// mesma mudança. Nada aqui promete o que não está no roadmap.

export const PRODUTO = {
  nome: "SCAP",
  significado: "Sistema Central de Administração Pública",
  descricaoCurta:
    "Sistema Central de Administração Pública: processo eletrônico, ouvidoria, transparência, bens, compras, pessoas, finanças e tributação numa plataforma só.",
  finalidade:
    "O SCAP é o sistema institucional do órgão público: da prefeitura e das entidades ligadas a ela (câmara, fundos, autarquias e previdência própria), ou de um órgão único. Tudo fica numa plataforma só: um login, um cadastro de pessoas, um fluxo de aprovação e uma trilha de auditoria. Cada módulo funciona sozinho e cresce junto com os outros.",
} as const;

export interface Pilar {
  nome: string;
  descricao: string;
}

/** Estágio de um módulo no roadmap. */
export type Estagio = "disponivel" | "em-construcao" | "planejado";

export const ESTAGIOS: Record<Estagio, { rotulo: string; descricao: string }> = {
  disponivel: {
    rotulo: "Disponível",
    descricao: "Funciona nesta versão; o órgão liga o que usar.",
  },
  "em-construcao": {
    rotulo: "Em construção",
    descricao: "Em desenvolvimento agora; parte da base já funciona.",
  },
  planejado: {
    rotulo: "Planejado",
    descricao: "Previsto no roadmap, ainda sem desenvolvimento.",
  },
};

export interface Modulo {
  nome: string;
  resumo: string;
  funcionalidades: string[];
}

export interface Area {
  id: string;
  nome: string;
  /** Fase do roadmap que entrega a área. */
  fase: string;
  estagio: Estagio;
  descricao: string;
  modulos: Modulo[];
}

/** Áreas e módulos do produto, na ordem do roadmap. */
export const AREAS: Area[] = [
  {
    id: "nucleo",
    nome: "Núcleo da plataforma",
    fase: "Base",
    estagio: "disponivel",
    descricao: "O que todos os módulos usam: acesso, auditoria, avisos, arquivos e marca.",
    modulos: [
      {
        nome: "Identidade e acesso",
        resumo: "Um login para todos os módulos, com permissão por unidade e perfil.",
        funcionalidades: [
          "Login pelo SSO da organização (Active Directory) ou por conta local",
          "Perfis atribuídos pelos grupos do SSO",
          "Permissão por unidade, com herança para as unidades abaixo",
          "Sincronização das contas do SSO",
          "Nova confirmação de senha para atos sensíveis",
        ],
      },
      {
        nome: "Auditoria e LGPD",
        resumo: "Quem fez o quê, quando e de onde, sem guardar segredo.",
        funcionalidades: [
          "Trilha de auditoria de cada ato, com cópia imutável",
          "Base legal, máscara e anonimização de dados pessoais",
          "Atendimento aos pedidos do titular",
        ],
      },
      {
        nome: "Avisos e comunicação",
        resumo: "O aviso chega a quem precisa, no canal que a pessoa usa.",
        funcionalidades: [
          "Central de notificações em tempo real",
          "Avisos por e-mail e WhatsApp",
          "Fale conosco e carta de serviços públicas",
        ],
      },
      {
        nome: "Arquivos e autenticidade",
        resumo: "Documentos guardados com segurança e verificáveis por qualquer pessoa.",
        funcionalidades: [
          "Armazenamento de arquivos com acesso por link assinado",
          "Busca em todo o conteúdo",
          "Assinatura eletrônica e verificação pública de autenticidade",
        ],
      },
      {
        nome: "Marca e acessibilidade",
        resumo: "Cada órgão com a sua identidade, acessível a todos.",
        funcionalidades: [
          "Nome, logotipo e cores do órgão",
          "Alto contraste e tamanho de fonte (e-MAG)",
          "Tradução para Libras (VLibras)",
        ],
      },
    ],
  },
  {
    id: "fundacao",
    nome: "Fundação de gestão pública",
    fase: "Fase 0",
    estagio: "em-construcao",
    descricao:
      "O que todo módulo de gestão precisa e que sai caro corrigir depois: vários órgãos na mesma instalação, cadastros comuns e documentos oficiais.",
    modulos: [
      {
        nome: "Clientes e entidades",
        resumo: "Vários órgãos na mesma instalação, sem um ver os dados do outro.",
        funcionalidades: [
          "Prefeitura com câmara, fundos, autarquias e RPPS, órgão único, empresa estatal ou organização privada",
          "Regime jurídico configurável por entidade (administração direta, autarquia, estatal ou privada)",
          "Entidade, unidade e departamento, com chefia titular e substituta",
          "Isolamento garantido pelo banco de dados",
          "Fuso, feriados, numeração por série e exercício e modelos de documento por órgão",
        ],
      },
      {
        nome: "Cadastros e tabelas nacionais",
        resumo: "Uma pessoa cadastrada uma vez serve a todos os módulos.",
        funcionalidades: [
          "Cadastro único de pessoas físicas e jurídicas, com CPF e CNPJ validados",
          "Endereço com CEP e município do IBGE",
          "Tabelas do IBGE, CBO, CNAE, PCASP e bancos, por exercício",
        ],
      },
      {
        nome: "Fluxos, documentos e relatórios",
        resumo: "Aprovação com prazo, documento com validade jurídica e relatório pronto.",
        funcionalidades: [
          "Fluxos de aprovação que vão direto à chefia imediata, com prazos em dias úteis e delegação",
          "Ofícios, memorandos e portarias numerados por setor e exercício",
          "Documentos em PDF/A com assinatura ICP-Brasil e carimbo do tempo",
          "Relatórios em PDF, CSV e XLSX, com agendamento",
        ],
      },
      {
        nome: "Migração e acesso do cidadão",
        resumo: "Os dados do sistema anterior entram conferidos; o cidadão entra pelo gov.br.",
        funcionalidades: [
          "Importação de dados com conferência de totais e relatório de divergências",
          "Login gov.br para cidadãos e servidores",
        ],
      },
    ],
  },
  {
    id: "pessoas",
    nome: "Pessoas",
    fase: "Fase 1",
    estagio: "planejado",
    descricao:
      "O que o servidor usa todo dia: dados funcionais, férias, frequência e pedidos ao RH, com a aprovação indo direto à chefia.",
    modulos: [
      {
        nome: "Cadastro e vida funcional",
        resumo: "A história do servidor num lugar só, pronta para a folha.",
        funcionalidades: [
          "Vínculos, cargos, funções e carreiras",
          "Regime estatutário (RPPS), celetista e comissionado (RGPS)",
          "Férias, licenças e afastamentos com aprovação da chefia",
          "Portarias emitidas como documento eletrônico",
        ],
      },
      {
        nome: "Frequência",
        resumo: "Ponto, espelho e abonos homologados pela chefia.",
        funcionalidades: [
          "Registro de ponto e espelho mensal",
          "Abonos e homologação pela chefia",
          "Portaria 671 para celetistas",
        ],
      },
      {
        nome: "Requerimentos e desenvolvimento",
        resumo: "Pedidos ao RH com resposta e prazo.",
        funcionalidades: [
          "Requerimentos com formulário, fluxo e resposta",
          "Estágio probatório, avaliação e capacitação",
        ],
      },
      {
        nome: "Portal do servidor",
        resumo: "O servidor resolve a vida funcional sem ir ao RH.",
        funcionalidades: [
          "Dados funcionais, férias, frequência e requerimentos",
          "Contracheque e informe de rendimentos (com a folha)",
        ],
      },
    ],
  },
  {
    id: "processo",
    nome: "Processo eletrônico, ouvidoria e transparência",
    fase: "Fase 2",
    estagio: "em-construcao",
    descricao:
      "O primeiro conjunto completo: a base já funciona e está sendo levada ao que os editais pedem.",
    modulos: [
      {
        nome: "Protocolo e processo eletrônico",
        resumo: "Do protocolo ao arquivamento, sem papel.",
        funcionalidades: [
          "NUP, autuação, juntada e tramitação entre unidades",
          "Despachos, sigilo e prazos",
          "Assinatura ICP-Brasil e PDF/A",
          "Classificação, temporalidade e eliminação (e-ARQ Brasil)",
        ],
      },
      {
        nome: "Ouvidoria e e-SIC",
        resumo: "Manifestações e pedidos de informação dentro dos prazos da lei.",
        funcionalidades: [
          "Manifestações da Lei 13.460, com carta de serviços",
          "Pedidos da LAI: 20 dias, prorrogação de 10 e recursos",
          "Relatório estatístico anual",
        ],
      },
      {
        nome: "Portal da Transparência",
        resumo: "O que a lei manda publicar, publicado.",
        funcionalidades: [
          "Publicações da LC 131 e da LAI, nos critérios do PNTP",
          "Dados abertos em JSON, CSV e XML",
          "Acessibilidade e-MAG",
        ],
      },
    ],
  },
  {
    id: "folha",
    nome: "Folha de pagamento",
    fase: "Fase 3",
    estagio: "planejado",
    descricao: "O cálculo do mês e as obrigações federais, sem depender de outro sistema.",
    modulos: [
      {
        nome: "Folha",
        resumo: "Rubricas configuráveis e cálculo conferido.",
        funcionalidades: [
          "Folha mensal, férias, 13º, rescisão e folhas complementares",
          "Rubricas e fórmulas configuráveis por órgão",
          "RPPS e RGPS",
          "Consignados com margem",
          "Arquivos bancários e contracheque",
        ],
      },
      {
        nome: "Obrigações",
        resumo: "As declarações do governo federal sem retrabalho.",
        funcionalidades: ["eSocial", "EFD-Reinf e DCTFWeb"],
      },
    ],
  },
  {
    id: "bens",
    nome: "Gestão de bens",
    fase: "Fase 4",
    estagio: "planejado",
    descricao: "Patrimônio, estoque, veículos e espaços do órgão.",
    modulos: [
      {
        nome: "Patrimônio",
        resumo: "Do tombamento à baixa, no padrão MCASP ou societário.",
        funcionalidades: [
          "Tombamento, transferência e termo de responsabilidade",
          "Depreciação e reavaliação conforme o regime da entidade",
          "Inventário com coletor ou aplicativo",
        ],
      },
      {
        nome: "Almoxarifado",
        resumo: "Estoque com requisição aprovada, custo médio e controle de EPIs.",
        funcionalidades: [
          "Entrada pelo XML da NF-e",
          "Requisição com aprovação",
          "Custo médio ponderado, estoque mínimo e fechamento mensal",
          "Controle de EPIs (CA, validade, grade de tamanhos e ficha de entrega integrada ao SESMT)",
        ],
      },
      {
        nome: "Frota",
        resumo: "Veículos, maquinário, motoristas e gastos sob controle.",
        funcionalidades: [
          "Viagens com aprovação e diário de bordo (hodômetro e horímetro)",
          "Abastecimento, manutenção e multas",
          "Motoristas com CNH e exames acompanhados",
        ],
      },
      {
        nome: "Oficina mecânica",
        resumo: "Plug-in opcional para manutenção própria de frota e maquinário.",
        funcionalidades: [
          "Ordens de serviço preventivas e corretivas integradas ao almoxarifado",
          "Controle de pneus (marcação, vida útil, movimentação e recapagem)",
          "Lubrificação, baterias, extintores, tacógrafos e checklists",
        ],
      },
      {
        nome: "Reservas e portaria",
        resumo: "Salas, equipamentos e visitantes.",
        funcionalidades: ["Reserva de salas e equipamentos", "Registro de visitantes"],
      },
    ],
  },
  {
    id: "compras",
    nome: "Compras, licitações e contratos",
    fase: "Fase 5",
    estagio: "planejado",
    descricao:
      "Contratações configuráveis por regime (Lei 14.133, Lei 13.303 ou compras privadas), do planejamento à fiscalização.",
    modulos: [
      {
        nome: "Planejamento das contratações",
        resumo: "A compra começa planejada.",
        funcionalidades: [
          "Plano de contratações anual (PCA)",
          "DFD, ETP e termo de referência",
          "Pesquisa de preços",
        ],
      },
      {
        nome: "Licitações e contratações diretas",
        resumo: "Da disputa ao resultado publicado.",
        funcionalidades: [
          "Perfis configuráveis: Lei 14.133 (com PNCP), Lei 13.303 (estatais) ou compras privadas",
          "Registro de preços, dispensa eletrônica e ordens de fornecimento",
        ],
      },
      {
        nome: "Contratos",
        resumo: "O contrato acompanhado até o fim.",
        funcionalidades: [
          "Gestão, medições e fiscalização",
          "Aditivos e apostilamentos",
          "Envio ao PNCP (quando aplicável)",
        ],
      },
    ],
  },
  {
    id: "financas",
    nome: "Finanças",
    fase: "Fase 6",
    estagio: "planejado",
    descricao: "Planejamento, contabilidade e prestação de contas, integrados aos outros módulos.",
    modulos: [
      {
        nome: "Planejamento orçamentário",
        resumo: "O orçamento do plano à lei.",
        funcionalidades: ["PPA, LDO e LOA"],
      },
      {
        nome: "Contabilidade e execução",
        resumo: "Núcleo financeiro/contábil com pacote público (PCASP) ou societário.",
        funcionalidades: [
          "Empenho, liquidação e pagamento (regime público) ou contas a pagar e a receber (estatal/privado)",
          "Plano de contas configurável (PCASP ou societário/CPC)",
          "Lançamentos vindos de bens, compras e pessoas",
          "Tesouraria e conciliação bancária",
        ],
      },
      {
        nome: "Prestação de contas",
        resumo: "Os relatórios que os órgãos de controle pedem.",
        funcionalidades: [
          "MSC, RREO e RGF para o SICONFI",
          "SIOPE e SIOPS",
          "Tribunal de Contas (TCE-MT, APLIC)",
        ],
      },
    ],
  },
  {
    id: "tributacao",
    nome: "Tributação (prefeituras)",
    fase: "Fase 7",
    estagio: "planejado",
    descricao: "A receita própria do município, já preparada para a reforma tributária.",
    modulos: [
      {
        nome: "Impostos e taxas",
        resumo: "Lançamento e cobrança dos tributos municipais.",
        funcionalidades: ["IPTU, ISS, ITBI e taxas", "Transição para IBS e CBS"],
      },
      {
        nome: "Dívida ativa",
        resumo: "O crédito não pago acompanhado até a cobrança.",
        funcionalidades: ["Inscrição e cobrança da dívida ativa"],
      },
      {
        nome: "Nota fiscal de serviço",
        resumo: "NFS-e no padrão nacional.",
        funcionalidades: ["Emissão de NFS-e no padrão nacional"],
      },
    ],
  },
  {
    id: "servicos-ti",
    nome: "Gestão de serviços de TI",
    fase: "Complementar",
    estagio: "disponivel",
    descricao:
      "Para a equipe de tecnologia do órgão: chamados, problemas, mudanças, ativos e projetos. Cada módulo é ligado conforme a necessidade.",
    modulos: [
      {
        nome: "Central de atendimento",
        resumo: "Chamados com prazo, fila por equipe e catálogo de ofertas.",
        funcionalidades: [
          "Incidentes e requisições com impacto, urgência e prazo em horário de expediente",
          "Catálogo de ofertas, aprovações e tarefas por etapa",
          "Atendimento em campo, triagem e relatório por secretaria",
          "Abertura e respostas pelo WhatsApp",
          "Importação e sincronização com o GLPI",
        ],
      },
      {
        nome: "Problemas, mudanças e riscos",
        resumo: "A causa tratada, a mudança com controle e o risco medido.",
        funcionalidades: [
          "Problemas e erros conhecidos com contorno",
          "Mudanças com avaliação, risco, janela, aprovação e congelamentos",
          "Matriz de riscos",
          "Ocorrências e página pública de situação dos serviços",
        ],
      },
      {
        nome: "Ativos e contratos",
        resumo: "O que a TI tem, onde está e o que foi contratado.",
        funcionalidades: [
          "Inventário de equipamentos e sistemas, com agente nas máquinas",
          "Relações entre ativos",
          "Fornecedores, contratos com vencimento e licenças com uso medido",
        ],
      },
      {
        nome: "Projetos e quadros",
        resumo: "Iniciativas com dono, prazo e tarefas.",
        funcionalidades: [
          "Projetos com tarefas, participantes, apontamento de horas e termo de abertura",
          "Quadros kanban com colunas personalizadas",
          "Produtos digitais e o seu ciclo de vida",
        ],
      },
      {
        nome: "Cofre de senhas",
        resumo: "Credenciais guardadas com acesso controlado.",
        funcionalidades: [
          "Pastas com permissão por pessoa",
          "Revelação, retirada e devolução registradas na auditoria",
          "Aviso de rotação",
        ],
      },
    ],
  },
  {
    id: "colaboracao",
    nome: "Colaboração e comunicação",
    fase: "Complementar",
    estagio: "disponivel",
    descricao:
      "Para o dia a dia de todos os servidores: comunicados, conhecimento, conversa e agenda.",
    modulos: [
      {
        nome: "Notícias e comunicados",
        resumo: "O comunicado chega a quem precisa.",
        funcionalidades: [
          "Notícias e comunicados com destaque",
          "Público-alvo por secretaria e unidade",
        ],
      },
      {
        nome: "Wiki",
        resumo: "O conhecimento do órgão num lugar só.",
        funcionalidades: ["Páginas em árvore", "Histórico de versões com restauração"],
      },
      {
        nome: "Mercúrio",
        resumo: "Conversa interna em tempo real.",
        funcionalidades: ["Salas e conversas diretas", "Avisos de mensagens não lidas"],
      },
      {
        nome: "Agenda, diretório e arquivos",
        resumo: "Quem é quem, o que acontece e onde está o documento.",
        funcionalidades: [
          "Agenda de eventos, pública ou interna",
          "Diretório de pessoas e setores",
          "Pastas de arquivos com permissão",
        ],
      },
    ],
  },
];

/** O que orienta o produto (seção 1 do roadmap). */
export const PRINCIPIOS: Pilar[] = [
  {
    nome: "Vários órgãos, um sistema",
    descricao:
      "Prefeitura, câmara, fundos, autarquias e previdência própria usam a mesma instalação. Cada registro sabe a que município e entidade pertence, e o banco de dados garante que um órgão não vê o do outro.",
  },
  {
    nome: "Nada fixo de um cliente",
    descricao:
      "Marca, fuso, feriados, numeração, fluxos, modelos de documento e tabelas são configuração. O que muda de um órgão para outro não fica no código.",
  },
  {
    nome: "Cada módulo completo",
    descricao:
      "Um módulo pode ser contratado e usado sozinho, sem depender de outro sistema. Quando os outros chegam, a ligação já está pronta: a mesma pessoa, o mesmo fluxo, a mesma auditoria.",
  },
  {
    nome: "Prestação de contas no produto",
    descricao:
      "As integrações com os órgãos de controle fazem parte do roadmap: eSocial, PNCP, SICONFI, Tribunal de Contas, NFS-e, gov.br e ICP-Brasil.",
  },
];

export const REGRAS_PUBLICAS: Pilar[] = [
  {
    nome: "Quem vê o quê",
    descricao:
      "A permissão vale na unidade e no perfil da pessoa, incluindo os grupos do SSO. Fora do alcance, o registro não aparece. Quem pede acompanha o próprio pedido, e administradores cuidam das configurações e da auditoria.",
  },
  {
    nome: "O que fica registrado",
    descricao:
      "Cada ato relevante entra na trilha de auditoria, com uma cópia que não se altera. A auditoria não guarda senha, segredo nem coordenada: o fato fica, o segredo não.",
  },
  {
    nome: "Dados pessoais",
    descricao:
      "Cada dado pessoal tem base legal. O que não precisa aparecer aparece mascarado, e o titular pode pedir acesso, correção e anonimização, como manda a LGPD.",
  },
  {
    nome: "O que nasce desligado",
    descricao:
      "Identidade e auditoria ficam sempre ligadas. Os demais módulos entram quando o órgão os ativa. Um módulo não lê o banco do outro: a ligação passa pelo núcleo.",
  },
];

export const PILARES: Pilar[] = [
  {
    nome: "Núcleo",
    descricao:
      "Identidade, auditoria, avisos, arquivos e marca. O núcleo fica sempre ligado e serve a todos os módulos.",
  },
  {
    nome: "Módulos de gestão",
    descricao:
      "Cada área da administração é um módulo, ligado ou desligado em Configurações → Módulos, conforme o que o órgão contratou.",
  },
  {
    nome: "Isolamento",
    descricao:
      "Cada módulo tem domínio, aplicação, infraestrutura e transporte próprios. Um não importa o outro: a ligação passa pelo núcleo, com auditoria na mesma transação do fato.",
  },
];

export const ACESSO = [
  "Um login para todos os módulos, pelo SSO do órgão ou por conta local.",
  "Cada pessoa vê o que a unidade e o perfil dela permitem.",
  "Todo ato relevante fica na trilha de auditoria.",
  "Documentos com autenticidade verificável por qualquer pessoa.",
] as const;

export interface ItemFAQ {
  q: string;
  a: string;
  fonte: string;
}

export interface SecaoFAQ {
  categoria: string;
  itens: ItemFAQ[];
}

export const FAQ: SecaoFAQ[] = [
  {
    categoria: "O SCAP",
    itens: [
      {
        q: "O que é o SCAP?",
        a: "SCAP significa Sistema Central de Administração Pública. É uma plataforma de gestão para prefeituras e para as entidades ligadas a elas: câmara, fundos, autarquias e previdência própria. Reúne processo eletrônico, ouvidoria, transparência e, pelo roadmap, gestão de bens, compras, pessoas, finanças e tributação.",
        fonte: "Identidade do produto",
      },
      {
        q: "O que já funciona e o que vem depois?",
        a: "Já funcionam o núcleo (login, permissões, auditoria, avisos, arquivos e marca) e os módulos complementares de serviços de TI, colaboração e comunicação, que o órgão liga em Configurações → Módulos. Estão em construção a fundação de gestão pública (vários órgãos na mesma instalação, cadastros comuns, documentos oficiais) e o processo eletrônico com ouvidoria e transparência. Pessoas, folha de pagamento, bens, compras, finanças e tributação vêm nas fases seguintes, nessa ordem. A página Sobre mostra o estágio de cada módulo.",
        fonte: "Roadmap do SCAP",
      },
      {
        q: "Como funciona o login corporativo com o Active Directory (AD)?",
        a: "O acesso usa o Single Sign-On (SSO) do órgão. Ao entrar, o sistema autentica no serviço de diretório e lê os grupos da pessoa no Active Directory, que viram os perfis e as permissões da lotação dela.",
        fonte: "Autenticação corporativa e mapeamento de grupos do AD",
      },
      {
        q: "O que fica ligado desde a instalação?",
        a: "Identidade e acesso (IAM) e a trilha de auditoria. Os demais módulos nascem desligados e entram em Configurações → Módulos.",
        fonte: "Configurações → Módulos",
      },
    ],
  },
  {
    categoria: "Módulos e implantação",
    itens: [
      {
        q: "Posso usar só um módulo?",
        a: "Sim. Cada módulo funciona sozinho, sem depender de outro sistema. Quando outro módulo é ligado, ele usa o mesmo cadastro de pessoas, os mesmos fluxos e a mesma auditoria.",
        fonte: "Princípio: cada módulo completo",
      },
      {
        q: "Serve para a prefeitura e também para um órgão único?",
        a: "Sim. A prefeitura entra com as entidades ligadas a ela (câmara, fundos, autarquias e previdência própria), e o órgão único, municipal ou não, entra sozinho. Os dois usam o mesmo modelo, e o banco de dados impede que um veja os dados do outro. A separação está em construção na fundação (Fase 0).",
        fonte: "Fundação: clientes e entidades",
      },
      {
        q: "O SCAP envia dados aos órgãos de controle?",
        a: "As integrações fazem parte do roadmap, no módulo de cada assunto: PNCP em compras, eSocial em pessoas, SICONFI e Tribunal de Contas em finanças, NFS-e em tributação.",
        fonte: "Roadmap do SCAP",
      },
    ],
  },
  {
    categoria: "Regras e políticas",
    itens: [
      {
        q: "Quem pode ver um registro?",
        a: "Quem tem a permissão na unidade dona, ou numa unidade acima dela. Fora do alcance, a consulta responde como se o registro não existisse. Criar fora do alcance é recusado.",
        fonte: "Escopo por unidade",
      },
      {
        q: "O que a auditoria guarda e o que não guarda?",
        a: "Guarda quem fez o quê, quando e de onde, com uma cópia que não se altera. Não guarda senha, segredo nem coordenada geográfica.",
        fonte: "Trilha de auditoria",
      },
      {
        q: "Como verifico se um documento é autêntico?",
        a: "Pelo código ou QR Code impresso no documento, na página Verificar autenticidade. Qualquer pessoa pode conferir, sem login.",
        fonte: "Verificação pública",
      },
      {
        q: "Por que um indicador aparece vazio?",
        a: "Porque não houve amostra no período. Vazio significa sem amostra. Não é zero e não é meta batida.",
        fonte: "Regra dos indicadores",
      },
    ],
  },
];
