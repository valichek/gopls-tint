--- @since 26.8.15
-- go files in gopls-tint's colors: yazi's own colors first, then these once gopls has answered

local M = {}

local function program()
	local home = os.getenv("HOME") or ""
	local gopath = (os.getenv("GOPATH") or ""):match("^[^:]+") or (home .. "/go")
	return gopath .. "/bin/gopls-tint-preview"
end

function M:peek(job)
	local plain = require(job.args.numbers and "numbered-code" or "code")
	local child = Command(program())
		:arg({
			"-numbers=" .. tostring(job.args.numbers == true),
			"-skip", tostring(job.skip),
			"-rows", tostring(job.area.h),
			"-tab", tostring(rt.preview.tab_size),
			tostring(job.file.path),
		})
		:stdout(Command.PIPED)
		:stderr(Command.NULL)
		:spawn()
	if not child then
		return plain:peek(job)
	end

	local line, event = child:read_line()
	if event == 0 and line == "pending\n" then
		plain:peek(job)
		line, event = child:read_line()
	end

	local total = event == 0 and tonumber(line:match("^ok (%d+)"))
	if not total then
		child:start_kill()
		return plain:peek(job)
	end

	local bound = math.max(0, total - job.area.h)
	if job.skip > bound then
		child:start_kill()
		return ya.emit("peek", { bound, only_if = job.file.url, upper_bound = true })
	end

	local lines = {}
	while true do
		line, event = child:read_line()
		if event ~= 0 then
			break
		end
		lines[#lines + 1] = line
	end
	ya.preview_widget(job, ui.Text.parse(table.concat(lines)):area(job.area))
end

function M:seek(job) require("code"):seek(job) end

return M
