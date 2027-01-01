package app.cbzmanager.server

import org.junit.Assert.assertEquals
import org.junit.Test

class AddressTest {
    @Test
    fun addresses() {
        for ((typed, want) in listOf(
            "192.168.1.10" to "http://192.168.1.10:7777",
            " Nas " to "http://nas:7777",
            "nas:8080/" to "http://nas:8080",
            "my_pc" to "http://my_pc:7777",
            "http://nas:7777/#/folder?path=x" to "http://nas:7777",
            "http://nas:80" to "http://nas",
            "nas:80" to "http://nas",
            "https://PC.tail1234.ts.net/" to "https://pc.tail1234.ts.net",
            "[fd7a::1]" to "http://[fd7a::1]:7777",
            "" to null,
            "http://" to null,
            "my pc" to null,
            "nas:port" to null,
            "ftp://nas" to null,
            "javascript://nas" to null,
        )) assertEquals(typed, want, address(typed))
    }

    @Test
    fun names() {
        assertEquals("S - 0002.cbz", plain("/home/me/Manga/S/S - 0002.cbz"))
        assertEquals("V001.cbr", plain("D:\\Manga\\V001.cbr"))
        assertEquals("What_ _1_.cbz", plain("/m/What? <1>.cbz"))
    }
}
