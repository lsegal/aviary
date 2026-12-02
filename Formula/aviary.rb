# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.61'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.61/aviary_v1.0.61_darwin_arm64.tar.gz'
      sha256 '5a432f02986da24abc559efbf2b84936fc8771108ef7c78996ad58845fc22766'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.61/aviary_v1.0.61_darwin_amd64.tar.gz'
      sha256 'beaaeb64ee51b8f0585169300c4d8a1e2e5f8f40d6ec82c07a2e453de6b7a1e8'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.61/aviary_v1.0.61_linux_arm64.tar.gz'
      sha256 '27d38f4a5a2ae230600f61f3008d280c82240d6b2c462f22c5be99bb4dbe5433'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.61/aviary_v1.0.61_linux_amd64.tar.gz'
      sha256 'e5f88c164346ff0bce1700346847a231ec5929f2b2a5784b6cc50a0453ec0697'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
