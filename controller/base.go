package controller

import (
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	"webapp/model"
	"webapp/utils"

	"github.com/gin-gonic/gin"
)

var UploadPath = "static/uploads/"
var UploadFilePath = "static/uploadsFile/"
var lastDelTime time.Time

const delInterval = 30 * time.Minute

// 获取CSRF
func GetCsrfToken(c *gin.Context) {
	params, _ := c.Get("params")
	c.Set("res", map[string]any{"err": nil, "data": params})
}

// 上传文件
func Upload(c *gin.Context) {
	var err error
	var dst string
	form, _ := c.MultipartForm()
	files := form.File["file"]
	for _, file := range files {
		dst = UploadPath + generateUniqueFileName(file.Filename)
		err = c.SaveUploadedFile(file, dst)
	}
	c.Set("res", map[string]any{"err": err, "data": dst})
}

// 上传文件
func UploadFile(c *gin.Context) {
	var err error
	var dst string
	form, _ := c.MultipartForm()
	files := form.File["file"]
	for _, file := range files {
		dst = UploadPath + generateUniqueFileName(file.Filename)
		err = c.SaveUploadedFile(file, dst)
	}
	if time.Since(lastDelTime) >= delInterval {
		DelFiles(UploadPath, 6*60*60)
		lastDelTime = time.Now()
	}
	c.Set("res", map[string]any{"err": err, "data": dst})
}

// 生成唯一文件名称
func generateUniqueFileName(originalFileName string) string {
	ext := filepath.Ext(originalFileName)
	now := time.Now()
	filename := now.Format("2006010215040503")
	uniqueFileName := fmt.Sprintf("%s%d%d%s", filename, now.UnixNano(), rand.Intn(1000), ext)
	return uniqueFileName
}

// ChangeFile把原路径图片剪切到新的目录
func ChangeFile(c *gin.Context) {
	params, _ := c.Get("params")
	p := params.(map[string]any)
	list, ok := p["list"].([]any)
	if !ok {
		c.Set("res", map[string]any{"err": nil, "data": ""})
		return
	}
	var success, failed int
	var errMsgs []string
	for _, item := range list {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		oldfile, ok := m["oldfile"].(string)
		newfile, _ := m["newfile"].(string)
		if !ok || oldfile == "" || newfile == "" {
			continue
		}
		// 核心修改：获取目标文件的目录路径
		// 无论 newfile 是 "static/plan/a.png" 还是 "static/plan/b/new_name.png"
		// filepath.Dir 都能准确提取出目录部分
		targetDir := filepath.Dir(newfile)
		// 动态创建目录（如果不存在），权限设置为 0755
		if err := os.MkdirAll(targetDir, 0755); err != nil {
			failed++
			errMsgs = append(errMsgs, "创建目录失败: "+targetDir+" -> "+err.Error())
			continue // 目录创建失败则跳过当前文件的移动
		}
		// 执行剪切操作（Rename即移动，比Copy+Delete性能更高）
		// 此操作会自动完成：移动到新目录 + 重命名为新文件名
		if err := os.Rename(oldfile, newfile); err != nil {
			failed++
			errMsg := "剪切失败: "
			// 使用 os.IsNotExist 判断更准确，兼容不同操作系统
			if os.IsNotExist(err) {
				errMsg = "源文件不存在: " + oldfile
			} else {
				errMsg += err.Error()
			}
			errMsg += " -> " + newfile
			errMsgs = append(errMsgs, errMsg)
		} else {
			success++
		}
	}
	var data = map[string]any{
		"success": success,
		"failed":  failed,
		"errors":  errMsgs,
		"total":   success + failed,
	}
	c.Set("res", map[string]any{"err": nil, "data": data})
}

// 下载文件
func DownFile(c *gin.Context) {
	rawPath := c.Param("filepath")

	// 1. 处理路径：移除前导斜杠（为了使其相对于 cwd，基于之前逻辑的工作上下文）
	// 使用 TrimPrefix 避免 Slicing 警告/恐慌
	fullPath := strings.TrimPrefix(rawPath, "/")

	// 2. 安全：规范化路径并防止目录遍历
	// filepath.Clean 移除多余的斜杠并解析 . 和 ..
	cleanPath := filepath.Clean(fullPath)
	if strings.Contains(cleanPath, "..") {
		c.String(http.StatusBadRequest, "Invalid path")
		return
	}

	// 3. 性能：直接使用 c.FileAttachment
	// c.FileAttachment 内部调用 http.ServeFile，它处理 os.Stat 和 404。
	// 手动添加 os.Stat 是一个冗余的系统调用。
	c.FileAttachment(cleanPath, filepath.Base(cleanPath))
}

// 删除文件
func DeleteFile(c *gin.Context) {
	params, _ := c.Get("params")
	p := params.(map[string]any)

	rawPath := p["filepath"].(string)

	// 1. 处理路径：与下载逻辑保持完全一致
	// 使用 TrimPrefix 避免 Slicing 警告，使其相对于 cwd
	fullPath := strings.TrimPrefix(rawPath, "/")

	// 2. 安全：规范化路径并防止目录遍历
	cleanPath := filepath.Clean(fullPath)
	if strings.Contains(cleanPath, "..") {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid path"})
		return
	}

	// 3. 执行删除
	// os.Remove 用于删除文件或空目录
	// 如果需要强制删除非空目录及其内容，请使用 os.RemoveAll
	err := os.Remove(cleanPath)

	if err != nil {
		if os.IsNotExist(err) {
			c.Set("res", map[string]any{"err": err, "data": "File not found", "code": 500})
			c.Abort()
			return
		}
		c.Set("res", map[string]any{"err": err, "data": "fail", "code": 500})
		c.Abort()
		return
	}
	c.Set("res", map[string]any{"err": nil, "data": "success"})
}

// 删除多文件
func DelFiles(dirPath string, seconds int) error {
	now := time.Now()
	if now.Sub(lastDelTime) < delInterval {
		return nil
	}
	lastDelTime = now

	duration := time.Duration(seconds) * time.Second
	return filepath.Walk(dirPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() && now.Sub(info.ModTime()) > duration {
			os.Remove(path)
		}
		return nil
	})
}

// 请求
func HandleHttp(c *gin.Context) {
	params, _ := c.Get("params")
	p := params.(map[string]any)
	response, err := utils.Http(p)
	if err != nil {
		c.Set("res", map[string]any{"err": err, "data": nil, "code": 500})
		c.Abort()
		return
	}
	c.Set("res", map[string]any{"err": nil, "data": response["body"]})
}

// 获取用户信息
func GetUser(c *gin.Context) {
	params, _ := c.Get("params")
	p := params.(map[string]any)
	// code 换取 access_token
	response, err := utils.GetAccessToken(p)
	if err != nil {
		c.Set("res", map[string]any{"err": err, "data": nil, "code": 500})
		c.Abort()
		return
	} else {
		body := response["body"].(map[string]any)
		if code, ok := body["code"].(float64); ok && code == 0 {
			// access_token 换取 用户信息
			access_token := body["data"].(map[string]any)["access_token"].(string)
			refresh_token := body["data"].(map[string]any)["refresh_token"].(string)
			user_response, err2 := utils.GetUserInfo(access_token)
			if err2 != nil {
				c.Set("res", map[string]any{"err": err2, "data": nil, "code": 500})
				c.Abort()
				return
			} else {
				user_body := user_response["body"].(map[string]any)
				// fmt.Printf("user_body---%+v \n", user_body)
				if code, ok := user_body["code"].(float64); ok && code == 0 {
					if data, ok := user_body["data"].(map[string]any); ok {
						name := fmt.Sprintf("%v", data["nickname"])
						username := fmt.Sprintf("%v", data["username"])
						phone := fmt.Sprintf("%v", data["mobile"])
						data["name"] = utils.Encrypt(name)
						data["phone"] = utils.Encrypt(phone)
						data["username"] = utils.Encrypt(username)
						if loginDate, ok := data["loginDate"].(string); ok {
							if t, err := time.Parse("2006-01-02 15:04:05", loginDate); err == nil {
								data["login_time"] = t.UnixMilli()
							}
						}
						data["password"] = "23ZVR791D1D9348606965B2D829DB16693FC223ZVR"
						data["status"] = "0"
						data["class_type"] = "1"
						data, _ = SetRoles(data)
						user := map[string]any{
							"id":            data["id"],
							"username":      data["username"],
							"role_id":       data["role_id"],
							"expire":        "",
							"access_token":  access_token,
							"refresh_token": refresh_token,
						}
						// 默认登录成功 生成token
						token, err := TokenUser(user, "username")
						if err == nil {
							user_body["token"] = token
							user_body["data"], _ = SetRoles(data)
							user_body["data"], _ = SetArea(data)
							user_body["data"], _ = SetTypes(data)
							user_body["data"], _ = SetLevels(data)
							go asyncUserData(user_body["data"].(map[string]any))
						} else {
							user_body["msg"] = err.Error()
						}
					}
					// fmt.Println("user_body---", user_body)
					c.Set("res", map[string]any{"err": nil, "data": user_body})
				}
			}
			return
		}
	}
	c.Set("res", map[string]any{"err": nil, "data": response["body"]})
}

// 同步用户信息
func asyncUserData(user map[string]any) {
	// id := fmt.Sprintf("%v", user["id"])
	user["id"] = fmt.Sprintf("%v", user["id"])
	exist, err := model.Query(map[string]any{
		"model": "t_user",
		"args":  fmt.Sprintf("id='%s'", user["id"]),
	})
	if err != nil {
		fmt.Printf("查询用户失败----%+v", err)
		return
	}
	data := map[string]any{
		"model": "t_user",
		"list": []any{
			user,
		},
	}
	if len(exist) > 0 {
		// 数据已存在, 更新数据
		err := model.Upd(data)
		if err != nil {
			fmt.Printf("更新数据失败----%+v", err)
			return
		}
		return
	} else {
		// 数据不存在，插入数据
		_, err := model.Add(data)
		if err != nil {
			fmt.Printf("插入数据失败----%+v", err)
			return
		}
	}
}

// 查看日志
func GetErrLog(c *gin.Context) {
	params, _ := c.Get("params")
	p := params.(map[string]any)

	if path, exist := p["path"].(string); exist {
		fileInfo, err := os.Stat(path)
		if err != nil {
			c.Set("res", map[string]any{"err": "File not found", "data": nil})
			return
		}

		if del, exist := p["del"].(bool); exist && del {
			err := clearLogFile(path)
			if err != nil {
				c.Set("res", map[string]any{"err": fmt.Sprintf("clear log failed: %v", err), "data": nil})
				return
			}
			c.Set("res", map[string]any{"err": nil, "data": "log content cleared"})
			return
		}

		if fileInfo.IsDir() {
			c.Set("res", map[string]any{"err": "path is a directory, not a file", "data": nil})
			return
		}

		const maxReadSize = 10 * 1024 * 1024
		var content []byte
		if fileInfo.Size() > maxReadSize {
			content, err = readLastBytes(path, maxReadSize)
		} else {
			content, err = os.ReadFile(path)
		}

		c.Set("res", map[string]any{"err": nil, "data": map[string]any{
			"path":       path,
			"content":    string(content),
			"size":       fileInfo.Size(),
			"actualRead": len(content),
			"modTime":    fileInfo.ModTime().Format(time.RFC3339),
			"truncated":  fileInfo.Size() > maxReadSize,
		}})
		return
	} else {
		c.Set("res", map[string]any{"err": "Params not found path", "data": nil})
		return
	}
}

func readLastBytes(filePath string, n int64) ([]byte, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	stat, err := file.Stat()
	if err != nil {
		return nil, err
	}

	startPos := stat.Size() - n
	if startPos < 0 {
		startPos = 0
	}

	_, err = file.Seek(startPos, io.SeekStart)
	if err != nil {
		return nil, err
	}

	return io.ReadAll(file)
}

// 清空日志文件内容（保留文件）
func clearLogFile(filePath string) error {
	file, err := os.OpenFile(filePath, os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return err
	}
	defer file.Close()

	_, err = file.WriteString("")
	return err
}
