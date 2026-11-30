package glpi

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yurythx/scap/internal/modules/atendimento/domain"
	"github.com/yurythx/scap/internal/platform/audit"
	"github.com/yurythx/scap/internal/platform/database"
)

// PaginaPadrao é quantos chamados se leem por vez.
const PaginaPadrao = 100

// Importador lê a Fonte e grava no atendimento. Sem Gravar, só simula.
type Importador struct {
	Fonte   Fonte
	Pool    *pgxpool.Pool
	Repo    domain.Repository
	Unidade *uuid.UUID
	Gravar  bool
	// Fuso das datas do GLPI, que vêm sem fuso, na hora do servidor dele.
	Fuso   *time.Location
	Pagina int
	// Mapa leva cada categoria à oferta, unidade e prioridade revisadas
	// (ADR 075). Pede uma Fonte que também seja Estrutura.
	Mapa *Mapa
	// Progresso recebe, a cada página, os chamados lidos e o total.
	Progresso func(feitos, total int)
	// Sincronizar atualiza os chamados já importados que mudaram no GLPI
	// (ADR 081). Desligado, o já importado não se toca.
	Sincronizar bool

	categorias     map[int]string
	secretarias    map[int]string // entidade do GLPI -> secretaria
	slas           []SLA
	metas          map[int]int // SLA do GLPI -> minutos
	ofertas        map[string]uuid.UUID
	catalogo       map[string]uuid.UUID // categorias do catálogo, pelo nome
	equipesUnidade map[uuid.UUID]uuid.UUID
	novas          map[string]bool
	pessoas        map[int]*pessoaCasada
}

type pessoaCasada struct {
	id   *uuid.UUID
	nome string
}

// Relatorio é o resultado da execução.
type Relatorio struct {
	Gravou       bool `json:"gravou"`
	Lidos        int  `json:"lidos"`
	Importados   int  `json:"importados"`
	JaImportados int  `json:"ja_importados"`
	// Atualizados são os já importados que mudaram no GLPI e a
	// sincronização trouxe de novo.
	Atualizados  int      `json:"atualizados"`
	OfertasNovas int      `json:"ofertas_novas"`
	SemPar       []string `json:"sem_par"`
	Erros        []string `json:"erros"`
	// Com o mapa: chamados com prazo do GLPI, unidades da tabela que ainda
	// não existem, e as linhas (secretaria/categoria) que a tabela não cobre.
	ComPrazo         int            `json:"com_prazo,omitempty"`
	UnidadesFaltando []string       `json:"unidades_faltando,omitempty"`
	SemDestino       map[string]int `json:"sem_destino,omitempty"`
	// Expediente é a política de prazos, os feriados e as equipes que vêm
	// do calendário e dos grupos do GLPI (ADR 078).
	Expediente *RelatorioExpediente `json:"expediente,omitempty"`
}

// errSemDestino é o chamado que a tabela não cobre: conta em SemDestino,
// não em Erros, que ficaria com uma linha por chamado.
var errSemDestino = errors.New("sem destino no mapa")

// Executar importa os chamados ainda não importados, página a página.
// Cada chamado entra na sua transação: o erro de um não desfaz os outros.
func (im *Importador) Executar(ctx context.Context) (Relatorio, error) {
	rel := Relatorio{Gravou: im.Gravar, SemPar: []string{}, Erros: []string{}}
	if im.Fuso == nil {
		im.Fuso = time.UTC
	}
	if im.Pagina <= 0 {
		im.Pagina = PaginaPadrao
	}
	cats, err := im.Fonte.Categorias(ctx)
	if err != nil {
		return rel, fmt.Errorf("categorias: %w", err)
	}
	im.categorias = map[int]string{}
	for _, c := range cats {
		im.categorias[c.ID] = c.Nome
	}
	if im.Mapa != nil {
		if err := im.lerEstrutura(ctx, &rel); err != nil {
			return rel, err
		}
	}
	if im.ofertas, err = im.jaImportados(ctx, "oferta"); err != nil {
		return rel, err
	}
	feitos, err := im.registrados(ctx)
	if err != nil {
		return rel, err
	}
	im.novas, im.pessoas = map[string]bool{}, map[int]*pessoaCasada{}
	if im.Mapa != nil {
		if err := im.aplicarExpediente(ctx, im.slas, &rel); err != nil {
			return rel, err
		}
	}
	for de := 0; ; de += im.Pagina {
		pagina, total, err := im.Fonte.Chamados(ctx, de, de+im.Pagina-1)
		if err != nil {
			return rel, fmt.Errorf("chamados %d: %w", de, err)
		}
		for _, ch := range pagina {
			rel.Lidos++
			if reg, ok := feitos[strconv.Itoa(ch.ID)]; ok {
				if !im.Sincronizar || (reg.versao != "" && reg.versao == ch.Modificado) {
					rel.JaImportados++
					continue
				}
				if err := im.atualizar(ctx, ch, reg.destino); err != nil {
					rel.Erros = append(rel.Erros, fmt.Sprintf("chamado %d: %v", ch.ID, err))
					continue
				}
				rel.Atualizados++
				continue
			}
			if err := im.importar(ctx, ch, &rel); errors.Is(err, errSemDestino) {
				continue
			} else if err != nil {
				rel.Erros = append(rel.Erros, fmt.Sprintf("chamado %d: %v", ch.ID, err))
				continue
			}
			rel.Importados++
		}
		if im.Progresso != nil {
			im.Progresso(rel.Lidos, total)
		}
		if err := ctx.Err(); err != nil {
			return rel, err
		}
		if len(pagina) == 0 || de+len(pagina) >= total {
			break
		}
	}
	rel.OfertasNovas = len(im.novas)
	for _, p := range im.pessoas {
		if p.id == nil && p.nome != "" {
			rel.SemPar = append(rel.SemPar, p.nome)
		}
	}
	if im.Gravar {
		err = database.WithTx(ctx, im.Pool, func(ctx context.Context, tx pgx.Tx) error {
			return audit.NewWriter(tx).Record(ctx, audit.Entry{
				Action: "atendimento.importacao.glpi", ResourceType: "atendimento_importacao", ResourceID: Origem,
				Metadata: map[string]any{"lidos": rel.Lidos, "importados": rel.Importados, "ja_importados": rel.JaImportados,
					"ofertas_novas": rel.OfertasNovas, "sem_par": len(rel.SemPar), "erros": len(rel.Erros)},
			})
		})
	}
	return rel, err
}

// lerEstrutura prepara o mapa: as secretarias pela árvore de entidades e
// os minutos de cada SLA. Gravar sem todas as unidades da tabela é erro;
// simular, não: a simulação existe para mostrar o que falta.
func (im *Importador) lerEstrutura(ctx context.Context, rel *Relatorio) error {
	rel.UnidadesFaltando, rel.SemDestino = im.Mapa.Faltam, map[string]int{}
	if im.Gravar && len(im.Mapa.Faltam) > 0 {
		return fmt.Errorf("crie antes as unidades da tabela: %s", strings.Join(im.Mapa.Faltam, ", "))
	}
	est, ok := im.Fonte.(Estrutura)
	if !ok {
		return errors.New("o mapa pede uma fonte que leia entidades e SLAs")
	}
	ents, err := est.Entidades(ctx)
	if err != nil {
		return fmt.Errorf("entidades: %w", err)
	}
	im.secretarias = map[int]string{}
	for _, e := range ents {
		im.secretarias[e.ID] = Secretaria(e.Nome)
	}
	slas, err := est.SLAs(ctx)
	if err != nil {
		return fmt.Errorf("SLAs: %w", err)
	}
	im.slas = slas
	im.metas = map[int]int{}
	for _, s := range slas {
		if min, ok := MetaMin(s.Tempo, s.Unidade); ok {
			im.metas[s.ID] = min
		}
	}
	return nil
}

func (im *Importador) jaImportados(ctx context.Context, tipo string) (map[string]uuid.UUID, error) {
	rows, err := im.Pool.Query(ctx, `SELECT id_origem, destino FROM atendimento_importacao WHERE origem = $1 AND tipo = $2`, Origem, tipo)
	if err != nil {
		return nil, fmt.Errorf("importados: %w", err)
	}
	defer rows.Close()
	out := map[string]uuid.UUID{}
	for rows.Next() {
		var id string
		var destino uuid.UUID
		if err := rows.Scan(&id, &destino); err != nil {
			return nil, err
		}
		out[id] = destino
	}
	return out, rows.Err()
}

// importar lê o que falta do chamado e, gravando, grava tudo de uma vez.
func (im *Importador) importar(ctx context.Context, ch Chamado, rel *Relatorio) error {
	tipo := Tipo(ch.Tipo)
	chave := fmt.Sprintf("%d:%s", ch.CategoriaID, tipo)
	var destino *Destino
	if im.Mapa != nil {
		sec := im.secretarias[ch.EntidadeID]
		d, ok := im.Mapa.Destino(sec, ch.CategoriaID)
		if !ok {
			rel.SemDestino[fmt.Sprintf("%s/%d", sec, ch.CategoriaID)]++
			return errSemDestino
		}
		destino, tipo = &d, d.Tipo
		// A mesma oferta junta as categorias que a tabela juntou.
		chave = "mapa:" + strings.ToLower(d.UnidadeNome+":"+d.Oferta)
		if _, ok := im.metas[ch.SLASolucao]; ok {
			if _, ok := im.metas[ch.SLAResposta]; ok {
				rel.ComPrazo++
			}
		}
	}
	l, err := im.ler(ctx, ch)
	if err != nil {
		return err
	}
	if _, ok := im.ofertas[chave]; !ok {
		im.novas[chave] = true
	}
	if !im.Gravar {
		return nil
	}
	_, conhecida := im.ofertas[chave]
	err = database.WithTx(ctx, im.Pool, func(ctx context.Context, tx pgx.Tx) error {
		var oferta uuid.UUID
		if destino != nil {
			oferta, err = im.ofertaDoMapa(ctx, tx, chave, *destino)
		} else {
			oferta, err = im.oferta(ctx, tx, chave, ch.CategoriaID, tipo)
		}
		if err != nil {
			return err
		}
		sol, err := im.gravarChamado(ctx, tx, ch, oferta, tipo, destino, l.solicitante, l.tecnico)
		if err != nil {
			return err
		}
		for i, a := range l.acomps {
			if err := im.gravarAcompanhamento(ctx, tx, sol, a, l.autores[i]); err != nil {
				return err
			}
		}
		if err := im.gravarAvaliacao(ctx, tx, sol, l.sat); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO atendimento_importacao (origem, tipo, id_origem, destino, versao, sincronizado_em)
			VALUES ($1, 'solicitacao', $2, $3, $4, now())`, Origem, strconv.Itoa(ch.ID), sol.ID, ch.Modificado)
		return err
	})
	if err != nil && !conhecida {
		// A oferta criada nesta transação foi desfeita com ela.
		delete(im.ofertas, chave)
	}
	return err
}

// oferta devolve a oferta da categoria e do tipo, criando-a inativa: a
// organização revisa o catálogo antes de abrir para pedidos novos.
func (im *Importador) oferta(ctx context.Context, tx pgx.Tx, chave string, categoria int, tipo string) (uuid.UUID, error) {
	if id, ok := im.ofertas[chave]; ok {
		return id, nil
	}
	nome := im.categorias[categoria]
	if strings.TrimSpace(nome) == "" {
		nome = "Sem categoria"
	}
	o, err := domain.NovaOferta(Cortar(Texto(nome, domain.NomeMax), domain.NomeMax), "", tipo, nil, im.Unidade, false)
	if err != nil {
		return uuid.Nil, err
	}
	if o, err = im.Repo.InsertOferta(ctx, tx, o); err != nil {
		return uuid.Nil, err
	}
	if err := marcar(ctx, tx, "oferta", chave, o.ID); err != nil {
		return uuid.Nil, err
	}
	im.ofertas[chave] = o.ID
	return o.ID, nil
}

// ofertaDoMapa devolve a oferta da tabela: a que já existe na unidade com
// esse nome, ou uma nova, ativa (a tabela já foi revisada), com a regra da
// fila que dá a prioridade aos pedidos novos, como a categoria dava o SLA.
func (im *Importador) ofertaDoMapa(ctx context.Context, tx pgx.Tx, chave string, d Destino) (uuid.UUID, error) {
	if id, ok := im.ofertas[chave]; ok {
		return id, nil
	}
	var id uuid.UUID
	err := tx.QueryRow(ctx, `SELECT id FROM atendimento_ofertas WHERE unidade_id = $1 AND lower(nome) = lower($2)
		ORDER BY ativa DESC, created_at LIMIT 1`, *d.Unidade, d.Oferta).Scan(&id)
	categoria, errCat := im.categoria(ctx, tx, d.Catalogo)
	if errCat != nil {
		return uuid.Nil, errCat
	}
	criada := false
	switch {
	case database.IsNoRows(err):
		criada = true
		o, err := domain.NovaOferta(Cortar(d.Oferta, domain.NomeMax), "", d.Tipo, nil, d.Unidade, true)
		if err != nil {
			return uuid.Nil, err
		}
		o.CategoriaID = categoria
		if o, err = im.Repo.InsertOferta(ctx, tx, o); err != nil {
			return uuid.Nil, err
		}
		id = o.ID
		if err := im.regra(ctx, tx, d, id); err != nil {
			return uuid.Nil, err
		}
	case err != nil:
		return uuid.Nil, err
	case categoria != nil:
		if _, err := tx.Exec(ctx, `UPDATE atendimento_ofertas SET categoria_id = $2 WHERE id = $1 AND categoria_id IS NULL`, id, *categoria); err != nil {
			return uuid.Nil, err
		}
	}
	// A oferta que já existia fica fora do desfazer da carga.
	if _, err := tx.Exec(ctx, `INSERT INTO atendimento_importacao (origem, tipo, id_origem, destino, criado)
		VALUES ($1, 'oferta', $2, $3, $4)`, Origem, chave, id, criada); err != nil {
		return uuid.Nil, err
	}
	im.ofertas[chave] = id
	return id, nil
}

// categoria acha pelo nome, ou cria, a categoria do catálogo (ADR 078).
// Vazio: sem categoria ("Outros").
func (im *Importador) categoria(ctx context.Context, tx pgx.Tx, nome string) (*uuid.UUID, error) {
	nome = strings.TrimSpace(nome)
	if nome == "" {
		return nil, nil
	}
	chave := strings.ToLower(nome)
	if id, ok := im.catalogo[chave]; ok {
		return &id, nil
	}
	var id uuid.UUID
	err := tx.QueryRow(ctx, `SELECT id FROM atendimento_categorias WHERE lower(btrim(nome)) = $1`, chave).Scan(&id)
	if database.IsNoRows(err) {
		c, err := domain.NovaCategoria(Cortar(nome, domain.CategoriaNomeMax), "", "", 0, true)
		if err != nil {
			return nil, err
		}
		if c, err = im.Repo.InsertCategoria(ctx, tx, c); err != nil {
			return nil, err
		}
		// Registrada como criada pela carga: o desfazer a leva junto.
		if err := marcarCriado(ctx, tx, "categoria", "nome:"+chave, c.ID); err != nil {
			return nil, err
		}
		id = c.ID
	} else if err != nil {
		return nil, err
	}
	if im.catalogo == nil {
		im.catalogo = map[string]uuid.UUID{}
	}
	im.catalogo[chave] = id
	return &id, nil
}

// TetoRegras é o limite de regras da fila por unidade (o mesmo da tela).
const TetoRegras = 30

// regra cria "oferta -> prioridade" na fila da unidade. Sem vaga, a oferta
// fica sem regra: a prioridade dos pedidos novos sai da matriz da política.
func (im *Importador) regra(ctx context.Context, tx pgx.Tx, d Destino, oferta uuid.UUID) error {
	n, err := im.Repo.ContarRegras(ctx, tx, d.Unidade)
	if err != nil || n >= TetoRegras {
		return err
	}
	var equipe *uuid.UUID
	if d.Unidade != nil && im.equipesUnidade != nil {
		if eq, ok := im.equipesUnidade[*d.Unidade]; ok {
			equipe = &eq
		}
	}
	r, err := domain.NovaRegra(domain.Regra{Ordem: n, Nome: Cortar("GLPI: "+d.Oferta, domain.NomeMax), OfertaID: &oferta, Prioridade: d.Prioridade, EquipeID: equipe})
	if err != nil {
		return err
	}
	r.UnidadeID = d.Unidade
	return im.Repo.InserirRegra(ctx, tx, r)
}

func (im *Importador) gravarChamado(ctx context.Context, tx pgx.Tx, ch Chamado, oferta uuid.UUID, tipo string, destino *Destino, solicitante, tecnico *pessoaCasada) (domain.Solicitacao, error) {
	abertura := im.data(ch.Abertura, time.Now().UTC())
	tipoGLPI := ch.Tipo
	if destino != nil {
		// O tipo da tabela decide a conclusão: resolvido ou atendido.
		tipoGLPI = tipoIncidente
		if tipo == domain.TipoRequisicao {
			tipoGLPI = tipoRequisicao
		}
	}
	estado := Estado(ch.Status, tipoGLPI)
	titulo := Texto(ch.Titulo, domain.NomeMax)
	if titulo == "" {
		titulo = fmt.Sprintf("Chamado %d do GLPI", ch.ID)
	}
	descricao := Texto(ch.Conteudo, domain.TextoMax)
	quem := ContaImportacao
	if solicitante != nil && solicitante.id != nil {
		quem = *solicitante.id
	} else if solicitante != nil && solicitante.nome != "" {
		descricao = Cortar("Pedido por "+solicitante.nome+" no GLPI.\n\n"+descricao, domain.TextoMax)
	}
	sol := domain.Solicitacao{
		ID: uuid.New(), Tipo: tipo, Estado: estado, Titulo: titulo, Descricao: strings.TrimSpace(descricao),
		OfertaID: oferta, UnidadeID: im.Unidade, SolicitanteID: quem,
		Impacto: Nivel(ch.Impacto), Urgencia: Nivel(ch.Urgencia), Respostas: map[string]string{},
		CreatedAt: abertura, UpdatedAt: abertura,
	}
	if tecnico != nil {
		sol.ResponsavelID = tecnico.id
	}
	if destino != nil {
		// A prioridade da tabela vale para todos; as metas, só para quem teve
		// SLA no GLPI: o histórico mostra o que foi prometido na época.
		p := destino.Prioridade
		sol.UnidadeID, sol.Prioridade = destino.Unidade, &p
		resposta, okR := im.metas[ch.SLAResposta]
		solucao, okS := im.metas[ch.SLASolucao]
		if okR && okS {
			sol.MetaRespostaMin, sol.MetaSolucaoMin = &resposta, &solucao
		}
	}
	var fim *time.Time
	sol.ResolvidaEm, sol.EncerradaEm, fim = im.marcos(estado, ch, abertura)
	if fim != nil {
		sol.UpdatedAt = *fim
	}
	salva, err := im.Repo.InsertSolicitacao(ctx, tx, sol)
	if err != nil {
		return domain.Solicitacao{}, err
	}
	salva.ResolvidaEm, salva.EncerradaEm = sol.ResolvidaEm, sol.EncerradaEm
	if err := im.Repo.UpdateSolicitacao(ctx, tx, salva); err != nil {
		return domain.Solicitacao{}, err
	}
	// A última atualização é a do GLPI, não a hora da carga (ADR 080).
	salva.UpdatedAt = im.data(ch.Modificado, sol.UpdatedAt)
	if _, err := tx.Exec(ctx, `UPDATE atendimento_solicitacoes SET updated_at = $2 WHERE id = $1`, salva.ID, salva.UpdatedAt); err != nil {
		return domain.Solicitacao{}, err
	}
	// O histórico mínimo: aberto, em atendimento quando houve (respeitando
	// takeintoaccountdate e waiting_duration do GLPI), e o fim.
	autor := ContaImportacao
	if salva.ResponsavelID != nil {
		autor = *salva.ResponsavelID
	}
	quando := im.data(ch.Modificado, abertura)
	if fim != nil {
		quando = *fim
	}
	inicioAtend := im.data(ch.Atribuido, abertura)
	if inicioAtend.Before(abertura) {
		inicioAtend = abertura
	}
	if inicioAtend.After(quando) {
		inicioAtend = quando
	}
	aberto := domain.EstadoAberto
	passos := []domain.Passagem{{Para: aberto, AutorID: &quem, Em: abertura}}
	if estado != aberto {
		emAtendimento := domain.EstadoEmAtendimento
		passos = append(passos, domain.Passagem{De: &aberto, Para: emAtendimento, AutorID: &autor, Em: inicioAtend})
		if estado != emAtendimento {
			if espera := time.Duration(ch.EsperaSegundos) * time.Second; espera > 0 && estado != domain.EstadoAguardandoServidor {
				inicioEspera := quando.Add(-espera)
				if inicioEspera.Before(inicioAtend) {
					inicioEspera = inicioAtend
				}
				if inicioEspera.Before(quando) {
					aguardando := domain.EstadoAguardandoServidor
					passos = append(passos,
						domain.Passagem{De: &emAtendimento, Para: aguardando, AutorID: &autor, Em: inicioEspera},
						domain.Passagem{De: &aguardando, Para: emAtendimento, AutorID: &autor, Em: quando},
					)
				}
			}
			passos = append(passos, domain.Passagem{De: &emAtendimento, Para: estado, AutorID: &autor, Em: quando})
		}
	}
	for _, p := range passos {
		p.SolicitacaoID = salva.ID
		if _, err := im.Repo.InsertPassagem(ctx, tx, p); err != nil {
			return domain.Solicitacao{}, err
		}
	}
	if salva.ResponsavelID != nil && salva.Estado != aberto {
		if err := im.Repo.AbrirAtribuicao(ctx, tx, salva.ID, *salva.ResponsavelID, salva.UnidadeID, inicioAtend); err != nil {
			return domain.Solicitacao{}, err
		}
		if fim != nil {
			if err := im.Repo.FecharAtribuicao(ctx, tx, salva.ID, *fim); err != nil {
				return domain.Solicitacao{}, err
			}
		}
	}
	return salva, nil
}

func (im *Importador) gravarAcompanhamento(ctx context.Context, tx pgx.Tx, sol domain.Solicitacao, a Acompanhamento, autor *pessoaCasada) error {
	texto := Texto(a.Texto, domain.TextoMax)
	quem := ContaImportacao
	if autor != nil && autor.id != nil {
		quem = *autor.id
	} else if autor != nil && autor.nome != "" {
		texto = Cortar("Escrito por "+autor.nome+" no GLPI.\n\n"+texto, domain.TextoMax)
	}
	if strings.TrimSpace(texto) == "" {
		return nil
	}
	c, err := im.Repo.InsertComentario(ctx, tx, domain.Comentario{
		ID: uuid.New(), SolicitacaoID: sol.ID, AutorID: &quem, Texto: strings.TrimSpace(texto),
		Interno: a.Privado == 1, CreatedAt: im.data(a.Em, sol.CreatedAt),
	})
	if err != nil {
		return err
	}
	return marcarCriado(ctx, tx, "acompanhamento", strconv.Itoa(a.ID), c.ID)
}

// pessoa casa a pessoa do GLPI com um usuário daqui, pelo e-mail e depois
// pelo login. A resposta fica guardada: cada pessoa se pergunta uma vez.
func (im *Importador) pessoa(ctx context.Context, id int) (*pessoaCasada, error) {
	if id <= 0 {
		return nil, nil
	}
	if p, ok := im.pessoas[id]; ok {
		return p, nil
	}
	g, err := im.Fonte.Pessoa(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("pessoa %d: %w", id, err)
	}
	p := &pessoaCasada{nome: g.NomeCompleto()}
	var achado uuid.UUID
	err = im.Pool.QueryRow(ctx, `SELECT id FROM users
		WHERE ($1 <> '' AND lower(email) = lower($1)) OR ($2 <> '' AND lower(username) = lower($2))
		ORDER BY ($1 <> '' AND lower(email) = lower($1)) DESC, active DESC LIMIT 1`, strings.TrimSpace(g.Email), strings.TrimSpace(g.Login)).Scan(&achado)
	switch {
	case database.IsNoRows(err):
	case err != nil:
		return nil, fmt.Errorf("pessoa %d: %w", id, err)
	default:
		p.id = &achado
	}
	im.pessoas[id] = p
	return p, nil
}

// data lê a data do GLPI ("2006-01-02 15:04:05", no fuso dele). Vazia ou
// ilegível, vale o padrão.
func (im *Importador) data(s string, padrao time.Time) time.Time {
	t, err := time.ParseInLocation(time.DateTime, strings.TrimSpace(s), im.Fuso)
	if err != nil {
		return padrao
	}
	return t.UTC()
}

// marcarCriado registra o que a carga criou e que outra execução pode já
// ter registrado (a categoria, a equipe, a política).
func marcarCriado(ctx context.Context, tx pgx.Tx, tipo, id string, destino uuid.UUID) error {
	_, err := tx.Exec(ctx, `INSERT INTO atendimento_importacao (origem, tipo, id_origem, destino) VALUES ($1, $2, $3, $4)
		ON CONFLICT DO NOTHING`, Origem, tipo, id, destino)
	return err
}

func marcar(ctx context.Context, tx pgx.Tx, tipo, id string, destino uuid.UUID) error {
	_, err := tx.Exec(ctx, `INSERT INTO atendimento_importacao (origem, tipo, id_origem, destino) VALUES ($1, $2, $3, $4)`, Origem, tipo, id, destino)
	return err
}
