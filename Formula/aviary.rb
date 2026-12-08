# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.114'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.114/aviary_v1.0.114_darwin_arm64.tar.gz'
      sha256 'd57f76b3e63b32cbcc7825b107ae9ad39c2ce9617228e84fb4769b2a6c1117e8'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.114/aviary_v1.0.114_darwin_amd64.tar.gz'
      sha256 '4256ae765ca0df5695d5bd78fc8b5bf7505c72851ced534da83394fc6b6c090b'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.114/aviary_v1.0.114_linux_arm64.tar.gz'
      sha256 '3f414b341e46e469eb18e87f9219d24ac90a4630fcb00192d32ba59c2435bc84'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.114/aviary_v1.0.114_linux_amd64.tar.gz'
      sha256 '56e8a00e293e55f1645bd7e8e236cc9cf6fa3bb705efbd06eb81cd14c9f01794'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
