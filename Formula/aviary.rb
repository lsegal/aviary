# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.214'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.214/aviary_v1.0.214_darwin_arm64.tar.gz'
      sha256 '0266a6744e09a8c5d57c9f498f0d7296ac7e686d3565c12dda36e077f5c7c267'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.214/aviary_v1.0.214_darwin_amd64.tar.gz'
      sha256 'f5c959e1e3f23417670f48d4fd5b5b843f0e094917b27fb0ea9665394379e006'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.214/aviary_v1.0.214_linux_arm64.tar.gz'
      sha256 'b55d4f59bb46415ded1935ead0b46cb6f5a63ce846af3423ecab56e10c6a6571'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.214/aviary_v1.0.214_linux_amd64.tar.gz'
      sha256 '164281695cb210d7a21c0862aaeadefddbaed1b9f85e31c79dd37bccac3d69d9'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
