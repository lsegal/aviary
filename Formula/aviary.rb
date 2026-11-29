# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.34'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.34/aviary_v1.0.34_darwin_arm64.tar.gz'
      sha256 '929a865a2dc4844e71e3b74e47eafa3d8576e4adbf2f3ce543e65dd459025332'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.34/aviary_v1.0.34_darwin_amd64.tar.gz'
      sha256 '9d9665e05349317222c4ab854a461ea59ba9075d11d9006c285dd041aa369e5a'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.34/aviary_v1.0.34_linux_arm64.tar.gz'
      sha256 'bac535922f84b4a8da53c181166b1c423a5d503a7877e5a79788f1c4fbdb47e7'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.34/aviary_v1.0.34_linux_amd64.tar.gz'
      sha256 'ead2dadf2a79f4daf351a4c2100f2317eabe724320414a74761fc2954869df46'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
