package core

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"
)

var ErrNotFound = errors.New("记录不存在")
var ErrAdminPhoneTaken = errors.New("该手机号已被其他后台账号使用")
var ErrUserPhoneTaken = errors.New("该手机号已被其他用户账号使用")
var ErrConflict = errors.New("数据已发生变化，请刷新后重试")
var ErrIdempotency = errors.New("重复请求标识已用于其他参数")
var ErrVideoPending = errors.New("相同的视频任务已提交，本次未重复扣分。请到生成记录查看进度。")

type Record struct {
	ID        string          `json:"id"`
	Owner     string          `json:"owner,omitempty"`
	Version   int64           `json:"version"`
	Data      json.RawMessage `json:"data"`
	CreatedAt time.Time       `json:"createdAt"`
}
type Template struct {
	GenerationOptions
	ImageSlots       []TemplateImageSlot `json:"imageSlots,omitempty"`
	SelectableModels []string            `json:"selectableModels,omitempty"`
	InputHint        string              `json:"inputHint,omitempty"`
	Family           string              `json:"family"`
	Deleted          bool                `json:"deleted,omitempty"`
	CoverAssetID     string              `json:"coverAssetId,omitempty"`
	Preview          string              `json:"preview,omitempty"`
	Title            string              `json:"title"`
	Category         string              `json:"category"`
	Kind             string              `json:"kind"`
	Cover            string              `json:"cover"`
	Prompt           string              `json:"prompt"`
	Description      string              `json:"description"`
	Published        bool                `json:"published"`
	Sort             int                 `json:"sort"`
	RequiredImages   int                 `json:"requiredImages"`
}
type JobInput struct {
	// Server snapshot. Set after hashing the client request.
	VideoTimeoutMinutes int `json:"videoTimeoutMinutes,omitempty"`

	ImageSlots        []int  `json:"imageSlots,omitempty"`
	ExpectedCostUnits *int64 `json:"expectedCostUnits,omitempty"`
	SourceID          string `json:"sourceId,omitempty"`
	Voice             string `json:"voice,omitempty"`
	Purpose           string `json:"purpose,omitempty"`
	Quality           string `json:"quality,omitempty"`
	Mode              string `json:"mode,omitempty"`
	// RecastMode is the relay's recast_mode of a video edit on a 原片复刻
	// card (recast.go), set when the job is checked.
	RecastMode string `json:"recastMode,omitempty"`
	Kind       string `json:"kind"`
	Prompt     string `json:"prompt"`
	Model      string `json:"model"`
	Resolution string `json:"resolution"`
	Ratio      string `json:"ratio"`
	Duration   int    `json:"duration"`
	TemplateID string `json:"templateId,omitempty"`
	// Feature: the 创作 preset it came from (ad, idphoto, tryon, remake …),
	// for 功能使用 statistics only.
	Feature  string   `json:"feature,omitempty"`
	Assets   []string `json:"assets"`
	ParentID string   `json:"parentId,omitempty"`
	// SessionID ties chat and generation jobs to an Agent project.
	SessionID string `json:"sessionId,omitempty"`
	// Part: which part of the project's long drama it makes (agent_film.go).
	Part int `json:"part,omitempty"`
	// Set by the API after session ownership checks. Older jobs have no snapshot.
	AgentTurn *AgentTurn `json:"agentTurn,omitempty"`
	// Revises is the earlier chat turn this one edits and asks again; that
	// turn leaves the conversation the model sees.
	Revises string `json:"revises,omitempty"`
	// About is the finished work a chat message is about: the user tapped
	// 接着拍, 剪短 or 做成视频 on that very one (its asset).
	About string `json:"about,omitempty"`
	// RemakeOrigin: a 一键复刻 begun in an Agent project, kept on its
	// preparation task, so however the task page is opened again the remake
	// goes back to that project with the user's request.
	RemakeOrigin *RemakeOrigin `json:"remakeOrigin,omitempty"`
	// Source "upload" marks a finished video an administrator uploaded for
	// the user: a work, but never a generation (no model, billing or stats).
	Source string `json:"source,omitempty"`
	// Mix: an AI混剪 job's choices (kind "mix", core/cloud_mix.go).
	Mix *MixInput `json:"mix,omitempty"`
}

// Uploaded reports a work uploaded through 作品管理 rather than generated.
func (in JobInput) Uploaded() bool { return in.Source == "upload" }

type Job struct {
	ActivationRequired  bool   `json:"-"`
	ResultAssetID       string `json:"resultAssetId,omitempty"`
	TemplateTitle       string `json:"templateTitle,omitempty"`
	CostUnits           int64  `json:"costUnits"`
	BillingState        string `json:"billingState,omitempty"`
	EstimatedCostMicros *int64 `json:"estimatedCostMicros,omitempty"`
	Stage               string `json:"stage,omitempty"`
	Deleted             bool   `json:"deleted,omitempty"`
	Featured            bool   `json:"featured,omitempty"`
	// Blocked: 内容安全 took the work down (work_meta), with WeChat's label.
	Blocked         bool      `json:"blocked,omitempty"`
	BlockReason     string    `json:"blockReason,omitempty"`
	WorkMetaVersion int64     `json:"workMetaVersion"`
	ReviewStatus    string    `json:"reviewStatus,omitempty"`
	ModelName       string    `json:"modelName,omitempty"`
	Retryable       bool      `json:"retryable"`
	ID              string    `json:"id"`
	UserID          string    `json:"userId"`
	UserName        string    `json:"userName,omitempty"`
	UserPhone       string    `json:"userPhone,omitempty"`
	Input           JobInput  `json:"input"`
	Status          string    `json:"status"`
	Progress        int       `json:"progress"`
	Result          string    `json:"result,omitempty"`
	Results         []string  `json:"results,omitempty"`
	ThumbnailURL    string    `json:"thumbnailUrl,omitempty"`
	Error           string    `json:"error,omitempty"`
	ErrorCode       int       `json:"errorCode,omitempty"`
	ErrorType       string    `json:"errorType,omitempty"`
	ErrorAction     string    `json:"errorAction,omitempty"`
	ErrorEditable   bool      `json:"editable,omitempty"`
	Demo            bool      `json:"demo"`
	Attempts        int       `json:"attempts"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
	Hash            string    `json:"-"`
	LeaseToken      string    `json:"-"`
	LeaseUntil      time.Time `json:"-"`
}

func NewID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}
func Digest(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
func NewJob(user, key string, input JobInput) Job {
	b, _ := json.Marshal(input)
	now := time.Now().UTC()
	return Job{ID: Digest(user + "\x00" + key)[:32], UserID: user, Input: input, Status: "queued", Hash: Digest(string(b)), CreatedAt: now, UpdatedAt: now}
}
func Data(v any) json.RawMessage { b, _ := json.Marshal(v); return b }

// RemakeOrigin is the Agent project a 一键复刻 began in and what the user
// asked there (its @图片N name that project's pictures).
type RemakeOrigin struct {
	Project string `json:"project"`
	Note    string `json:"note,omitempty"`
	// Refs: each 图片N / 视频N the request could name, its material then
	// (the project's numbers move when a material is removed).
	Refs map[string]string `json:"refs,omitempty"`
}
