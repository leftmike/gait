package agent

import (
	"github.com/leftmike/gait/config"
	"github.com/leftmike/gait/model"
	"github.com/leftmike/gait/tool"
)

type Agent struct {
	SkillDirs []string

	AgentConfig config.AgentConfig
	Client      model.Client
	Model       model.Model
	Tools       map[string]tool.Tool

	skills []*skill
}

/*
<environment>
     cwd: /tmp/claude-1000/s/431200572423/scratchpad/fh/proj
     os: Linux 6.6.114.1-microsoft-standard-WSL2 (x86_64)
     shell: bash (commands run in bash -lc)
     date: 2026-12-12
     </environment>
*/

func (ag *Agent) initSkills() {
	for _, dir := range ag.SkillDirs {
		var err error
		ag.skills, err = readSkills(dir, ag.skills)
		_ = err // XXX: log the error
	}
}
