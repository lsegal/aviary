# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.197'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.197/aviary_v1.0.197_darwin_arm64.tar.gz'
      sha256 '4af6ae6062d83b85d16e83a4facb5acc6d091a6350ff17c35f55240d6ea5b817'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.197/aviary_v1.0.197_darwin_amd64.tar.gz'
      sha256 '7e930970319fa6060fe9861630a5a4f1473d88dfe2fea143023417644e99035f'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.197/aviary_v1.0.197_linux_arm64.tar.gz'
      sha256 'efe37e5f8749c922fbe9c3d6ded4904ec3c8be0550af8cb47f2b85dab3e0466b'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.197/aviary_v1.0.197_linux_amd64.tar.gz'
      sha256 '007a3e489abe4df4bf445beac26058bbce2c12e229d778bff8c0d0184c2047f5'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
