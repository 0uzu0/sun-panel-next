package httpapi

import (
 "bytes"
 "net/http"
 "net/http/httptest"
 "strconv"
 "strings"
 "testing"
 "github.com/gin-gonic/gin"
 "github.com/0uzu0/sun-panel-next/backend/internal/database"
 "gorm.io/driver/sqlite"
 "gorm.io/gorm"
)
func testDashboardDB(t *testing.T)*gorm.DB{
 t.Helper()
 db,err:=gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"),&gorm.Config{})
 if err!=nil{t.Fatal(err)}
 if err=db.AutoMigrate(&database.Dashboard{},&database.DashboardGroup{},&database.DashboardCard{});err!=nil{t.Fatal(err)}
 return db
}
func callDashboard(t *testing.T,db *gorm.DB,uid uint,method,path,body string,fn func(*gin.Context))*httptest.ResponseRecorder{
 t.Helper();gin.SetMode(gin.TestMode);r:=gin.New()
 // Gin only populates c.Param when the registered route contains a wildcard.
 // Keep the concrete URL for the request, but register the matching route shape.
 routePath:=path
 switch {
 case strings.Contains(path,"/cards/order"):
  routePath="/groups/:id/cards/order"
 case method==http.MethodPost && strings.Contains(path,"/cards"):
  routePath="/groups/:id/cards"
 case method==http.MethodDelete && strings.HasPrefix(path,"/cards/"):
  routePath="/cards/:cardId"
 }
 r.Handle(method,routePath,func(c *gin.Context){c.Set("user_id",uid);fn(c)})
 req:=httptest.NewRequest(method,path,bytes.NewBufferString(body));req.Header.Set("Content-Type","application/json")
 w:=httptest.NewRecorder();r.ServeHTTP(w,req);return w
}
func TestDashboardGetCreatesOwnedDefault(t *testing.T){
 db:=testDashboardDB(t);h:=&DashboardHandler{DB:db}
 w:=callDashboard(t,db,41,http.MethodGet,"/dashboard","",h.Get)
 if w.Code!=200{t.Fatalf("expected 200, got %d: %s",w.Code,w.Body.String())}
 var groups int64;db.Model(&database.DashboardGroup{}).Where("user_id = ?",41).Count(&groups)
 if groups!=1{t.Fatalf("expected one default group, got %d",groups)}
 var other int64;db.Model(&database.Dashboard{}).Where("user_id = ?",42).Count(&other)
 if other!=0{t.Fatalf("unexpected dashboard for another user")}
}
func TestDashboardCardOwnershipAndURLValidation(t *testing.T){
 db:=testDashboardDB(t);h:=&DashboardHandler{DB:db}
 group:=database.DashboardGroup{DashboardID:1,UserID:7,Title:"Mine"};if err:=db.Create(&group).Error;err!=nil{t.Fatal(err)}
 card:=database.DashboardCard{GroupID:group.ID,UserID:8,Title:"Other",URL:"https://example.com"};if err:=db.Create(&card).Error;err!=nil{t.Fatal(err)}
 w:=callDashboard(t,db,7,http.MethodDelete,"/cards/"+strconv.Itoa(int(card.ID)),"",h.DeleteCard)
 if w.Code!=404{t.Fatalf("cross-owner delete should be 404, got %d",w.Code)}
 w=callDashboard(t,db,7,http.MethodPost,"/groups/"+strconv.Itoa(int(group.ID))+"/cards",`{"title":"bad","url":"javascript:alert(1)"}`,h.CreateCard)
 if w.Code!=400{t.Fatalf("unsafe URL should be rejected, got %d",w.Code)}
 var count int64;db.Model(&database.DashboardCard{}).Where("id = ?",card.ID).Count(&count)
 if count!=1{t.Fatal("cross-owner card was modified")}
}
func TestReorderCardsRequiresExactOwnedSet(t *testing.T){
 db:=testDashboardDB(t);h:=&DashboardHandler{DB:db}
 group:=database.DashboardGroup{DashboardID:1,UserID:9,Title:"Mine"};if err:=db.Create(&group).Error;err!=nil{t.Fatal(err)}
 a:=database.DashboardCard{GroupID:group.ID,UserID:9,Title:"A"};b:=database.DashboardCard{GroupID:group.ID,UserID:9,Title:"B"}
 if err:=db.Create(&a).Error;err!=nil{t.Fatal(err)};if err:=db.Create(&b).Error;err!=nil{t.Fatal(err)}
 path:="/groups/"+strconv.Itoa(int(group.ID))+"/cards/order"
 body:=`{"ordered_ids":[`+strconv.Itoa(int(b.ID))+","+strconv.Itoa(int(a.ID))+`]}`
 w:=callDashboard(t,db,9,http.MethodPatch,path,body,h.ReorderCards)
 if w.Code!=204{t.Fatalf("expected reorder success, got %d: %s",w.Code,w.Body.String())}
 var got []database.DashboardCard;db.Where("group_id = ?",group.ID).Order("sort_order asc").Find(&got)
 if len(got)!=2||got[0].ID!=b.ID||got[1].ID!=a.ID{t.Fatalf("order not persisted: %+v",got)}
 w=callDashboard(t,db,9,http.MethodPatch,path,`{"ordered_ids":[`+strconv.Itoa(int(a.ID))+`]}`,h.ReorderCards)
 if w.Code!=400{t.Fatalf("partial reorder should fail, got %d",w.Code)}
}
