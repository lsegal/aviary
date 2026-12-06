# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.99'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.99/aviary_v1.0.99_darwin_arm64.tar.gz'
      sha256 '1df5eb8bbb51ba59d67d9654ba2f0ccbc35b5f9a0193a80d1a1af5cab5cea173'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.99/aviary_v1.0.99_darwin_amd64.tar.gz'
      sha256 'a741d45106f6724a4eebf0c1032d3262e0d75ef52f2dd830d353f054b7e0afbc'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.99/aviary_v1.0.99_linux_arm64.tar.gz'
      sha256 'b8278d452e4f5d4b59a04c1b32b3e1031f41fc7e325aa8508ca7683d641228bf'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.99/aviary_v1.0.99_linux_amd64.tar.gz'
      sha256 '4096226056e5b07da3858629bb0d137a1f22e50b65fb85264c014b15b9a302ac'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
