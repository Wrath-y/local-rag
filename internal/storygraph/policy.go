package storygraph

// PublicationPolicy 是发布端可冻结的关系基数与变化规则。未声明的谓词
// 保留原来的状态冲突检查，不通过模糊相似度判断两个姓名是否同一人。
type PublicationPolicy struct {
	Locations map[string]Location `json:"locations,omitempty"`
	Cautions  map[string]string   `json:"cautions,omitempty"`
	Version   int                 `json:"version"`
	Multiple  []string            `json:"multiple"`
	PairState map[string]string   `json:"pair_state"`
	Aliases   map[string]string   `json:"aliases"`
}

var pairs = map[string]string{
	"盟友": "alliance", "同盟": "alliance", "结盟": "alliance", "决裂": "alliance", "解除同盟": "alliance", "和解": "alliance", "反目": "alliance", "绝交": "alliance",
	"成婚": "marriage", "和离": "marriage", "结婚": "marriage", "离婚": "marriage", "夫妻": "marriage",
}

func Policy(characters []Name) PublicationPolicy {
	ns := names{}
	for _, c := range characters {
		ns.register(c)
	}
	aliases := map[string]string{}
	for name, actual := range ns {
		if name != actual && actual != "" && ns.resolve(actual) != "" {
			aliases[name] = actual
		}
	}
	return PublicationPolicy{Version: 1, Aliases: aliases, PairState: pairs, Multiple: []string{
		"朋友", "好友", "挚友", "同门", "同学", "同事", "合伙人", "伙伴", "战友", "师兄", "师姐", "师弟", "师妹", "弟子", "徒弟", "师父", "师傅", "师承", "师尊", "同伴", "仇人", "敌人", "同盟", "兄弟", "姐妹", "哥哥", "弟弟", "姐姐", "妹妹", "子女", "儿子", "女儿", "手下", "部下", "同僚", "救助", "救过", "救下", "保护", "帮助", "背叛", "击败", "收养", "收留", "徒弟是", "弟子是", "朋友是", "师父是", "friend", "friends", "ally", "disciple", "student", "mentor", "sibling", "colleague", "partner", "enemy",
	}}
}
