# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.348'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.348/aviary_v1.0.348_darwin_arm64.tar.gz'
      sha256 '023c758808fafbff49036b83c0d069a371369c31c594071bbbae7be7811a6a01'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.348/aviary_v1.0.348_darwin_amd64.tar.gz'
      sha256 '817363820fa27d812c3baa790f2f977b007a7d0fc94fbd7b35a19fa690ec716e'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.348/aviary_v1.0.348_linux_arm64.tar.gz'
      sha256 'd1590e7cf759114c248d782a776157fd2cb4b7831ed3d8fc7ee8cc7ea1856c64'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.348/aviary_v1.0.348_linux_amd64.tar.gz'
      sha256 'a302f2abfbff29c6c724d32fe472b596d39c1e3f38a700d0153f2b80a4eac3e2'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
