# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.23'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.23/aviary_v1.0.23_darwin_arm64.tar.gz'
      sha256 '3519e9f55b230e8144755d4dacc2fc8a8cbb3a06df3bf774c8a5ae2e9467f7b7'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.23/aviary_v1.0.23_darwin_amd64.tar.gz'
      sha256 '642888d9118933d4bf42e307176f1059ff90a6637037251c49176078dbfcd7fe'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.23/aviary_v1.0.23_linux_arm64.tar.gz'
      sha256 'f29203ad524ee2e501492625f4917aa579e349f7b60f568c74ec5cfa5b83fcdf'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.23/aviary_v1.0.23_linux_amd64.tar.gz'
      sha256 '7c644e51b029122deafde43e323de55ff1dede5aeb530504a4c4ae91c4f665da'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
