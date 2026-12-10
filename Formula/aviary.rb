# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.151'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.151/aviary_v1.0.151_darwin_arm64.tar.gz'
      sha256 '6b6231afaf881b7f8a8396e0932314fe9ab38826161667b592bc3cbcd389147d'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.151/aviary_v1.0.151_darwin_amd64.tar.gz'
      sha256 '662b61737e50fdcfb4dd4525cb28196e8e6e36ae41e333ffeaede84a76ef2db9'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.151/aviary_v1.0.151_linux_arm64.tar.gz'
      sha256 'fe5f4137ccbc56a5209e8e4c178f1087a017dad4b3d0ad0c2ba1daac1933bdee'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.151/aviary_v1.0.151_linux_amd64.tar.gz'
      sha256 '39d3c4a08f35f7540516fcaddc225cca73bf350a5d214dd54430df014d399e3c'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
