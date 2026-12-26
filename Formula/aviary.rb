# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.321'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.321/aviary_v1.0.321_darwin_arm64.tar.gz'
      sha256 '845f76ac41bc8fc24a43a5a863d74cbc2d15c2766bdbc6c85dfebbd0b7af173e'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.321/aviary_v1.0.321_darwin_amd64.tar.gz'
      sha256 '32350160e0f410e66ae91279d19125288ce2854c6658ecc1a49756b924cba8c7'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.321/aviary_v1.0.321_linux_arm64.tar.gz'
      sha256 '0d5e31a3b5a41467939c9ab74ebd19b17ff7b60e973b38ce57cc1321e5631682'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.321/aviary_v1.0.321_linux_amd64.tar.gz'
      sha256 '49dc4546f1178155c146b631da241f31974cd2649492386708166f8ea07710fb'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
