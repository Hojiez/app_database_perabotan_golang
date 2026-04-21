package main

import (
	"database/sql"
	"fmt"
	"log"
	"net/http"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	_ "github.com/go-sql-driver/mysql"
)

var db *sql.DB

// --- STRUCTS (Model Data) ---
type UserLogin struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type Barang struct {
	ID    string `json:"id_barang"`
	Nama  string `json:"nama_barang"`
	Harga int    `json:"harga"`
	Stok  int    `json:"stok"`
}

type Transaksi struct {
	IDBarang string `json:"id_barang"`
	Jumlah   int    `json:"jumlah"`
}

func main() {
	var err error
	// Konfigurasi Database (Sesuaikan jika ada password)
	dsn := "root:@tcp(127.0.0.1:3306)/database_toko?parseTime=true"
	db, err = sql.Open("mysql", dsn)
	if err != nil {
		log.Fatal("Gagal inisialisasi database:", err)
	}
	defer db.Close()

	if err = db.Ping(); err != nil {
		log.Fatal("Gagal koneksi database:", err)
	}
	fmt.Println("Database MySQL Terhubung!")

	// Inisialisasi Router Gin
	r := gin.Default()

	// Middleware CORS
	r.Use(cors.Default())

	// Static Files (Menyajikan folder 'public' seperti di Express)
	// Static Files
	r.StaticFile("/", "./public/index.html")      // Ini untuk halaman login awal
	r.StaticFile("/admin", "./public/admin.html") // Rute untuk dashboard admin
	r.StaticFile("/kasir", "./public/kasir.html") // Rute untuk kasir

	// --- AUTH & BARANG ---
	r.POST("/api/login", func(c *gin.Context) {
		var req UserLogin
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Format input salah"})
			return
		}

		var role, username string
		err := db.QueryRow("SELECT role, username FROM users WHERE username = ? AND password = ?", req.Username, req.Password).Scan(&role, &username)

		if err != nil {
			if err == sql.ErrNoRows {
				c.JSON(http.StatusUnauthorized, gin.H{"success": false, "message": "Username atau password salah!"})
			} else {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			}
			return
		}
		c.JSON(http.StatusOK, gin.H{"success": true, "role": role, "username": username})
	})

	r.GET("/api/barang", func(c *gin.Context) {
		search := c.DefaultQuery("search", "")
		rows, err := db.Query("SELECT id_barang, nama_barang, harga, stok FROM barang WHERE nama_barang LIKE ?", "%"+search+"%")
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		defer rows.Close()

		var barangs []Barang
		for rows.Next() {
			var b Barang
			if err := rows.Scan(&b.ID, &b.Nama, &b.Harga, &b.Stok); err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			barangs = append(barangs, b)
		}

		// Jika kosong, kembalikan array kosong bukan null
		if barangs == nil {
			barangs = []Barang{}
		}
		c.JSON(http.StatusOK, barangs)
	})

	r.POST("/api/barang/add", func(c *gin.Context) {
		var b Barang
		if err := c.ShouldBindJSON(&b); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Format input salah"})
			return
		}

		_, err := db.Exec("INSERT INTO barang (id_barang, nama_barang, harga, stok) VALUES (?, ?, ?, ?)", b.ID, b.Nama, b.Harga, b.Stok)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"message": "Barang berhasil ditambahkan!"})
	})

	r.PUT("/api/barang/:id", func(c *gin.Context) {
		id := c.Param("id")
		var b Barang
		if err := c.ShouldBindJSON(&b); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Format input salah"})
			return
		}

		_, err := db.Exec("UPDATE barang SET nama_barang = ?, harga = ?, stok = ? WHERE id_barang = ?", b.Nama, b.Harga, b.Stok, id)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"message": "Data barang berhasil diperbarui!"})
	})

	r.DELETE("/api/barang/:id", func(c *gin.Context) {
		id := c.Param("id")
		_, err := db.Exec("DELETE FROM barang WHERE id_barang = ?", id)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"message": "Barang telah dihapus!"})
	})

	// --- TRANSAKSI ---
	r.POST("/api/transaksi", func(c *gin.Context) {
		var t Transaksi
		if err := c.ShouldBindJSON(&t); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Format input salah"})
			return
		}

		_, err := db.Exec("CALL sp_CatatTransaksi(?, ?)", t.IDBarang, t.Jumlah)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"message": "Transaksi Berhasil! Stok dipotong."})
	})

	// --- ANALYTICS & STATS ---
	r.GET("/api/admin-stats", func(c *gin.Context) {
		query := `
			SELECT 
				COALESCE((SELECT SUM(total_harga) FROM transaksi), 0) as total_revenue,
				(SELECT COUNT(*) FROM transaksi) as total_sales,
				(SELECT COUNT(*) FROM barang WHERE stok < 5) as low_stock_count
		`
		var totalRevenue, totalSales, lowStockCount int
		err := db.QueryRow(query).Scan(&totalRevenue, &totalSales, &lowStockCount)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		c.JSON(http.StatusOK, gin.H{
			"total_revenue":   totalRevenue,
			"total_sales":     totalSales,
			"low_stock_count": lowStockCount,
		})
	})

	r.GET("/api/revenue-trend", func(c *gin.Context) {
		query := `
			SELECT DATE(waktu_transaksi) as transaction_date, SUM(total_harga) as daily_revenue 
			FROM transaksi 
			WHERE waktu_transaksi >= DATE_SUB(CURDATE(), INTERVAL 6 DAY)
			GROUP BY DATE(waktu_transaksi)
			ORDER BY transaction_date ASC
		`
		rows, err := db.Query(query)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		defer rows.Close()

		// Menggunakan map slice untuk menyederhanakan respons JSON
		var trends []map[string]interface{}
		for rows.Next() {
			var date string
			var revenue int
			if err := rows.Scan(&date, &revenue); err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			trends = append(trends, map[string]interface{}{
				"transaction_date": date,
				"daily_revenue":    revenue,
			})
		}
		if trends == nil {
			trends = []map[string]interface{}{}
		}
		c.JSON(http.StatusOK, trends)
	})

	r.GET("/api/top-selling", func(c *gin.Context) {
		query := `
			SELECT b.nama_barang, SUM(t.jumlah) as total_terjual
			FROM transaksi t
			JOIN barang b ON t.id_barang = b.id_barang
			GROUP BY t.id_barang
			ORDER BY total_terjual DESC
			LIMIT 3
		`
		rows, err := db.Query(query)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		defer rows.Close()

		var topSelling []map[string]interface{}
		for rows.Next() {
			var nama string
			var terjual int
			if err := rows.Scan(&nama, &terjual); err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			topSelling = append(topSelling, map[string]interface{}{
				"nama_barang":   nama,
				"total_terjual": terjual,
			})
		}
		if topSelling == nil {
			topSelling = []map[string]interface{}{}
		}
		c.JSON(http.StatusOK, topSelling)
	})

	// Jalankan Server
	fmt.Println("Server berjalan di http://localhost:3000")
	r.Run(":3000")
}
